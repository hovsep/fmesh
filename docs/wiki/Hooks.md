A hook is a function F-Mesh calls at a fixed point of a run. Use hooks for concerns around your
logic: logging, metrics, tracing, checks, tests. There are three levels:

- **Mesh**: the run, each cycle, components added and removed
- **Component**: each activation
- **Port**: signals and pipes on one port

Every hook takes a `context.Context` first and returns an `error`. Register hooks with
`SetupHooks(func(h *Hooks) { ... })`, which returns an error, or at construction with the
`fmesh.WithHooks`, `component.WithHooks` and `port.WithHooks` options. Several hooks of one kind run
in registration order. Hooks cannot be added while the mesh runs: `SetupHooks` then fails with
`fmesh.ErrStructureLocked`.

API reference: [mesh hooks](https://pkg.go.dev/github.com/hovsep/fmesh#Hooks),
[component hooks](https://pkg.go.dev/github.com/hovsep/fmesh/component#Hooks),
[port hooks](https://pkg.go.dev/github.com/hovsep/fmesh/port#Hooks).

## The order of every hook

A two-component mesh, `a → b`, with every hook traced. Signals are put on `a.in` before `Run`:

<!-- snippet: hooks/order#body output -->
```go
a, b := traced("a", true), traced("b", false)
fm, err := fmesh.New("mesh", fmesh.WithHooks(func(h *fmesh.Hooks) {
    h.BeforeRun(func(ctx context.Context, fm *fmesh.FMesh) error { trace("BeforeRun"); return nil })
    h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        trace(fmt.Sprintf("  BeforeCycle #%d", cc.Cycle.Number()))
        return nil
    })
    h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        trace(fmt.Sprintf("  AfterCycle #%d", cc.Cycle.Number()))
        return nil
    })
    h.AfterRun(func(ctx context.Context, fm *fmesh.FMesh) error { trace("AfterRun"); return nil })
}))
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(a, b); err != nil {
    log.Fatal(err)
}
if err := a.OutputByName("out").PipeTo(b.InputByName("in")); err != nil {
    log.Fatal(err)
}
if err := a.InputByName("in").PutPayloads(0); err != nil {
    log.Fatal(err)
}
fmt.Println("-- Run")
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/YiBgQKo5w5H) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/order/main.go)</sup>

<details>
<summary>Output</summary>

```text
    OnSignalsAdded a.in
-- Run
    OnClear a.out
BeforeRun
  BeforeCycle #1
    BeforeActivation a
    activation function a
    OnSignalsAdded a.out
    AfterActivation a
  AfterCycle #1
    OnClear a.in
    OnSignalsAdded b.in
    OnSignalsDelivered a.out
    OnClear a.out
  BeforeCycle #2
    BeforeActivation b
    activation function b
    AfterActivation b
  AfterCycle #2
    OnClear b.in
  BeforeCycle #3
  AfterCycle #3
AfterRun
```

</details>
<!-- /snippet -->

1. `OnClear` on output ports, clearing what the previous run left
2. `BeforeRun`
3. For each cycle:
   - `BeforeCycle`
   - for each component with input, concurrently: `BeforeActivation`, the activation function,
     `AfterActivation` (port hooks fire as the function puts signals)
   - `AfterCycle`
   - the mesh checks whether to stop
   - the drain: `OnClear` on the inputs of activated components; then, per pipe, `OnSignalsAdded`
     on the destination and `OnSignalsDelivered` on the source; then `OnClear` on the source
4. `AfterRun`, also after an error

## Mesh hooks

| Hook | When it runs | Argument |
|------|--------------|----------|
| `OnComponentAdded` | `AddComponents` added a component | `*ComponentAddedContext` (`FMesh`, `Component`) |
| `OnComponentRemoved` | `RemoveComponents` removed a component (already unpiped and detached) | `*ComponentRemovedContext` (`FMesh`, `Component`) |
| `BeforeRun` | Before the first cycle | `*FMesh` |
| `AfterRun` | When `Run` returns, also after an error | `*FMesh` |
| `BeforeCycle` | At the start of each cycle, after the previous drain | `*CycleContext` (`FMesh`, `Cycle`) |
| `AfterCycle` | After all activations of the cycle, before the drain | `*CycleContext` |

<!-- snippet: hooks/mesh#body output -->
```go
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
err = fm.SetupHooks(func(h *fmesh.Hooks) {
    h.OnComponentAdded(func(ctx context.Context, ca *fmesh.ComponentAddedContext) error {
        fmt.Printf("added %q\n", ca.Component.Name())
        return nil
    })
    h.BeforeRun(func(ctx context.Context, fm *fmesh.FMesh) error {
        fmt.Printf("starting mesh %q\n", fm.Name())
        return nil
    })
    h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        fmt.Printf("cycle #%d starts\n", cc.Cycle.Number())
        return nil
    })
    h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        fmt.Printf("cycle #%d: %d activation(s)\n", cc.Cycle.Number(), cc.Cycle.ActivationResults().Len())
        return nil
    })
    h.AfterRun(func(ctx context.Context, fm *fmesh.FMesh) error {
        fmt.Printf("mesh %q done\n", fm.Name())
        return nil
    })
})
if err != nil {
    log.Fatal(err)
}

c, err := component.New("worker",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(c); err != nil {
    log.Fatal(err)
}
_ = c.InputByName("in").PutPayloads(1)
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/ckOdcfhjJ89) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/mesh/main.go)</sup>

<details>
<summary>Output</summary>

```text
added "worker"
starting mesh "mesh"
cycle #1 starts
cycle #1: 1 activation(s)
cycle #2 starts
cycle #2: 0 activation(s)
mesh "mesh" done
```

</details>
<!-- /snippet -->

The mesh has two **default hooks**, and yours run after them:

- a `BeforeRun` hook validates the mesh structure (an empty mesh fails with
  `fmesh.ErrNoComponents`);
- an `AfterCycle` hook logs the cycle's results at `slog.LevelDebug` when the mesh logger is enabled
  at that level.

A mesh hook runs inside `Run`, so calling `fm.Run` from one, `AfterRun` included, returns
`fmesh.ErrAlreadyRunning`. To chain runs, call `Run` again after it returns. A `BeforeCycle` hook
may put signals on input ports: see
[Delivering signals into a running mesh](Running-a-mesh#delivering-signals-into-a-running-mesh).

## Component hooks

| Hook | When it runs | Argument |
|------|--------------|----------|
| `OnCreation` | At the end of `component.New`, after all options and plugins | `*Component` |
| `BeforeActivation` | Before the activation function | `*Component` |
| `AfterActivation` | After the activation, once, whatever the outcome | `*ActivationContext` (`Component`, `Result`) |

<!-- snippet: hooks/component#body output -->
```go
c, err := component.New("processor",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        if this.InputByName("in").Signals().FirstPayloadOrDefault("") == "boom" {
            panic("boom")
        }
        return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
    }),
    component.WithHooks(func(h *component.Hooks) {
        h.BeforeActivation(func(ctx context.Context, c *component.Component) error {
            fmt.Println("activation starts")
            return nil
        })
        h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
            r := ac.Result
            switch {
            case r.IsError(), r.IsPanic():
                fmt.Println("failed:", r.Code())
            case r.IsWaiting():
                fmt.Println("waiting for inputs")
            default:
                fmt.Println("done:", r.Code())
            }
            return nil
        })
    }),
)
if err != nil {
    log.Fatal(err)
}
ctx := context.Background()
for _, payload := range []string{"fine", "boom"} {
    _ = c.InputByName("in").PutPayloads(payload)
    c.MaybeActivate(ctx)
    _ = c.ClearInputs(ctx)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/UvXqeVrPXqc) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/component/main.go)</sup>

<details>
<summary>Output</summary>

```text
activation starts
done: Success
activation starts
failed: Finished with panic
```

</details>
<!-- /snippet -->

- **`AfterActivation` always runs, exactly once**, like a `finally` block: after success, an error, a
  panic, waiting, and even when `BeforeActivation` failed. One hook sees every outcome: branch on
  `Result.Code()`, `IsError()`, `IsPanic()` or `IsWaiting()`.
- **A failing `BeforeActivation` skips the function.** The component still counts as activated, so
  its inputs are cleared like those of any failed activation.
- **A hook error** sets the result to `ActivationCodeFailed`; it counts as an activation error.
- **A hook panic** is recovered like a function panic: `ActivationCodePanicked`. A later hook error
  never turns a panic into `ActivationCodeFailed`.
- **The error says which hook**: a `*component.HookError` (`Hook` is `"beforeActivation"` or
  `"afterActivation"`), wrapping the hook's error or its `*component.PanicError`. See
  [Where a failure happened](Error-handling#where-a-failure-happened).
- **A failing hook ends a wait.** If the function returned `ErrWaitKeepingInputs` and an
  `AfterActivation` hook fails, the result is `ActivationCodeFailed` and the inputs are cleared.

### A hook that writes outputs

Put it in `AfterActivation` and run it only on success. Written in `BeforeActivation`, the outputs
would be sent even when the function fails, and on every activation that waits.

<!-- snippet: hooks/writes-outputs#hook -->
```go
h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
    if ac.Result.Code() != component.ActivationCodeOK {
        return nil // write only after a success
    }
    return ac.Component.OutputByName("audit").PutPayloads("processed")
})
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/1M4edpPNruK) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/writes-outputs/main.go)</sup>
<!-- /snippet -->

<!-- snippet: hooks/writes-outputs#body output -->
```go
c, err := component.New("processor",
    component.WithInputs("in"),
    component.WithOutputs("out", "audit"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        n, err := this.InputByName("in").Signals().FirstAs[int]()
        if err != nil {
            return err
        }
        return this.OutputByName("out").PutPayloads(n * 2)
    }),
    component.WithHooks(func(h *component.Hooks) {
        h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
            if ac.Result.Code() != component.ActivationCodeOK {
                return nil // write only after a success
            }
            return ac.Component.OutputByName("audit").PutPayloads("processed")
        })
    }),
)
if err != nil {
    log.Fatal(err)
}
ctx := context.Background()
for _, payload := range []any{21, "x"} {
    _ = c.ClearOutputs(ctx)
    _ = c.InputByName("in").PutPayloads(payload)
    r := c.MaybeActivate(ctx)
    _ = c.ClearInputs(ctx)
    fmt.Println(r.Code(), c.OutputByName("audit").Signals().Len())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/1M4edpPNruK) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/writes-outputs/main.go)</sup>

<details>
<summary>Output</summary>

```text
Success 1
Failed 0
```

</details>
<!-- /snippet -->

If the extra step must share the component's own error path, compose it into the activation function
instead: see [Composing activation functions](Components#composing-activation-functions).

### Timing a component

<!-- snippet: hooks/timing#body output -->
```go
var (
    start time.Time
    total time.Duration
    timed int
)
// One component never activates twice at once, so this needs no lock.
// Hooks on several components that share one value need a mutex.
c, err := component.New("slow",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        time.Sleep(time.Millisecond)
        return nil
    }),
    component.WithHooks(func(h *component.Hooks) {
        h.BeforeActivation(func(ctx context.Context, c *component.Component) error {
            start = time.Now()
            return nil
        })
        h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
            total += time.Since(start)
            timed++
            return nil
        })
    }),
)
if err != nil {
    log.Fatal(err)
}
ctx := context.Background()
for range 3 {
    _ = c.InputByName("in").PutPayloads(1)
    c.MaybeActivate(ctx)
    _ = c.ClearInputs(ctx)
}
fmt.Println(timed, "activations,", total >= 3*time.Millisecond)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/FWcHGD50cVh) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/timing/main.go)</sup>

<details>
<summary>Output</summary>

```text
3 activations, true
```

</details>
<!-- /snippet -->

For timings of every component without writing hooks, use the
[profiler](Ready-made-plugins#profiler-time-every-component).

## Port hooks

Port hooks are set per port: with `SetupHooks`, or with `port.WithHooks` where the port is created,
also through `component.WithInput(name, port.WithHooks(...))`. To give many ports the same hooks,
wrap them in a [port plugin](Plugins#port-plugins).

| Hook | When it runs | Argument (fields) |
|------|--------------|-------------------|
| `OnSignalsAdded` | Signals are added to the port | `*SignalsAddedContext` (`Port`, `SignalsAdded`) |
| `OnSignalsDelivered` | A flush delivered signals through one pipe. Fires on the **source** port, once per destination | `*SignalsDeliveredContext` (`SourcePort`, `DestinationPort`, `SignalsDelivered`) |
| `OnClear` | The port is cleared | `*ClearContext` (`Port`, `SignalsCleared`) |
| `OnInboundPipe` | A pipe to this port is created | `*InboundPipeContext` (`DestinationPort`, `SourcePort`) |
| `OnOutboundPipe` | A pipe from this port is created | `*OutboundPipeContext` (`SourcePort`, `DestinationPort`) |
| `OnInboundUnpipe` | A pipe to this port was removed (observer) | `*InboundPipeContext` |
| `OnOutboundUnpipe` | A pipe from this port was removed (observer) | `*OutboundPipeContext` |

<!-- snippet: hooks/port#body output -->
```go
producer, err := component.New("producer",
    component.WithInputs("go"),
    component.WithOutput("result", port.WithHooks(func(h *port.Hooks) {
        h.OnOutboundPipe(func(ctx context.Context, op *port.OutboundPipeContext) error {
            fmt.Printf("pipe %s -> %s.%s\n", op.SourcePort.Name(), op.DestinationPort.ComponentName(), op.DestinationPort.Name())
            return nil
        })
        h.OnSignalsDelivered(func(ctx context.Context, d *port.SignalsDeliveredContext) error {
            fmt.Printf("%s -> %s carried %d signal(s)\n",
                d.SourcePort.Name(), d.DestinationPort.Name(), len(d.SignalsDelivered))
            return nil
        })
    })),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return this.OutputByName("result").PutPayloads("a", "b")
    }),
)
if err != nil {
    log.Fatal(err)
}
consumer, err := component.New("consumer",
    component.WithInput("data", port.WithHooks(func(h *port.Hooks) {
        h.OnSignalsAdded(func(ctx context.Context, sa *port.SignalsAddedContext) error {
            for _, sig := range sa.SignalsAdded {
                fmt.Printf("%s.%s got %v\n", sa.Port.ComponentName(), sa.Port.Name(), sig.Payload())
            }
            return nil
        })
        h.OnClear(func(ctx context.Context, cl *port.ClearContext) error {
            fmt.Printf("%s cleared %d signal(s)\n", cl.Port.Name(), cl.SignalsCleared)
            return nil
        })
    })),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("traced")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(producer, consumer); err != nil {
    log.Fatal(err)
}
if err := producer.OutputByName("result").PipeTo(consumer.InputByName("data")); err != nil {
    log.Fatal(err)
}
_ = producer.InputByName("go").PutPayloads(true)
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/7r6ST_C9DlL) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/port/main.go)</sup>

<details>
<summary>Output</summary>

```text
pipe result -> consumer.data
consumer.data got a
consumer.data got b
result -> data carried 2 signal(s)
data cleared 2 signal(s)
```

</details>
<!-- /snippet -->

`OnSignalsAdded` fires on the destination and cannot tell who sent the signals, or whether they came
through a pipe or a direct `PutSignals`. `OnSignalsDelivered` names both ends, so it can count
traffic per pipe:

- It fires only from a flush, once per pipe, **after** the destination accepted the signals.
- `port.ForwardSignals`, `ForwardWithFilter` and `ForwardWithMap` do not fire it: they are not
  pipes.
- With fan-out, every destination gets the same `*signal.Signal` pointers.

On a component with `WithRetry`, a failed attempt's outputs are reset before the next attempt. That
fires `OnClear` on each changed output port, and `OnSignalsAdded` when the port's earlier signals are
put back.

## Which context a hook receives

| Fired from | Context |
|------------|---------|
| Anything inside `Run` (`BeforeRun`, cycles, activations, drain) | The run context, with the time-limit deadline |
| `Run` clearing the previous run's outputs (`OnClear`), and `AfterRun` | The caller's context |
| `component.New`, `AddComponents` / `RemoveComponents`, `PipeTo` / `Unpipe` / `UnpipeAll` | `context.Background()` |
| `PutSignals` / `PutPayloads` called directly | `context.Background()` |

So `OnSignalsAdded` sees the run context when signals come through a pipe or
`PutSignalGroupsContext`, and `context.Background()` when you put them by hand.

## Errors in hooks

Hooks that run **before** something can stop it, so they are **fail-fast**: the first error skips
the other hooks of the same kind. These are `BeforeRun`, `BeforeCycle`, `BeforeActivation`,
`OnCreation`, `OnSignalsAdded` and the pipe hooks. Every other hook observes something that already
happened: all hooks of that kind run, and their errors are joined. `AfterRun`, `AfterCycle` and
`AfterActivation` run even when their `Before` hook failed.

<!-- snippet: hooks/fail-fast#body output -->
```go
fm, err := fmesh.New("guarded", fmesh.WithUnlimitedCycles())
if err != nil {
    log.Fatal(err)
}
err = fm.SetupHooks(func(h *fmesh.Hooks) {
    h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        if cc.Cycle.Number() > 100 {
            return errors.New("runaway mesh")
        }
        return nil
    })
})
if err != nil {
    log.Fatal(err)
}
loop, err := component.New("loop",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
    }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(loop); err != nil {
    log.Fatal(err)
}
_ = loop.LoopbackPipe("out", "in")
_ = loop.InputByName("in").PutPayloads("again")

ri, err := fm.Run(context.Background())
fmt.Println(err)
fmt.Println(ri.Cycles.Last().Number())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/-2V66mW6VON) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hooks/fail-fast/main.go)</sup>

<details>
<summary>Output</summary>

```text
failed to run cycle: beforeCycle hook failed: runaway mesh
101
```

</details>
<!-- /snippet -->

| Failing hook | Effect |
|--------------|--------|
| `OnCreation` | `component.New` fails and returns no component |
| `OnComponentAdded` | `AddComponents` fails. All components stay added, and the hooks still run for every one |
| `OnComponentRemoved` | `RemoveComponents` fails. All components stay removed, and the hooks still run for every one |
| `BeforeRun` | `Run` returns the error; no cycle runs |
| `AfterRun` | `Run` returns the error, joined to the run's own error if it has one |
| `BeforeCycle` / `AfterCycle` | The run stops with the error. A failing `BeforeCycle` skips the cycle's activations; `AfterCycle` still runs |
| `BeforeActivation` / `AfterActivation` | The result becomes `ActivationCodeFailed` with a `*component.HookError`. Under `StopOnFirstErrorOrPanic` the mesh stops |
| `OnSignalsAdded` | The put is undone: the port goes back to its previous signals |
| `OnSignalsDelivered` | The flush fails, but the delivery is not undone. The source port is not cleared |
| `OnClear` | The clear is not undone, but the caller gets the error. In the drain, the run stops with `fmesh.ErrFailedToDrain`; while `Run` clears the previous run's outputs, `Run` returns the error before `BeforeRun`, with no `RuntimeInfo` |
| `OnOutboundPipe` / `OnInboundPipe` | `PipeTo` fails and that pipe is removed. Pipes made earlier in the same call stay |

A hook that panics is recovered only where the panic would otherwise kill the process: on an
activation goroutine. That covers component hooks and the port hooks fired while a component
activates (its own `PutSignals`, the reset between retries); the panic becomes an
`ActivationCodePanicked` result. Mesh hooks, and port hooks fired by the drain or by your own calls,
run on the goroutine that called `Run` (or `New`, `AddComponents`, `PipeTo`, `PutSignals`), so their
panic reaches that caller. `AfterRun` still runs first. A panic in `AfterRun` itself reaches the
caller too, but the mesh is left ready for the next `Run`.

## Best practices

- **Keep hooks cheap.** They run inside the run loop: a slow `AfterCycle` slows every cycle, and port
  hooks fire on every put and clear, the drain included. Send slow work to a buffered channel read by
  your own goroutine.
- **Observe, don't steer.** Change signals in activation functions, not in hooks. A hook that clears
  or adds signals fights the scheduler. (`BeforeCycle` feeding a mesh is the exception, and the
  [feed plugin](Ready-made-plugins#feed-signals-from-a-channel) does it for you.)
- **Guard shared state.** Component and port hooks fire from concurrent activation goroutines.
- **Mind the order.** Hooks of one kind run in registration order, and a failing `Before` hook skips
  the ones after it.

To package hooks so they attach to any port, component or mesh, including the `OnComponentAdded`
pattern that instruments every component, see [Plugins](Plugins).
