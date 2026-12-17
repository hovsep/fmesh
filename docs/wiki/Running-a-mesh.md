This page covers what `Run(ctx)` does, when it stops, and what it guarantees. To read what happened
in a run, see [Inspecting a run](Inspecting-a-run); for every option, [Configuration](Configuration).

## What Run does

1. You build the mesh, connect pipes, and put initial signals on input ports.
2. You call `Run(ctx)`. It **blocks** until the mesh stops.
3. Each cycle, every component with at least one input signal activates, once. Ready components
   run **concurrently**, on up to `GOMAXPROCS` goroutines (`WithMaxConcurrency`,
   `WithUnlimitedConcurrency`).
4. Then the mesh checks whether to stop, and if not, drains: inputs that were read are cleared and
   output signals move through pipes to downstream input ports.
5. When `Run` returns, you read results from output ports and from the returned
   [`RuntimeInfo`](Inspecting-a-run).

```mermaid
sequenceDiagram
    participant Caller
    participant Mesh
    participant Components
    Caller->>Mesh: Run(ctx)
    Mesh->>Mesh: clear outputs of the previous run, BeforeRun hooks
    loop every cycle
        Mesh->>Mesh: BeforeCycle hooks
        Mesh->>Components: activate every ready component (concurrently)
        Components-->>Mesh: activation results
        Mesh->>Mesh: AfterCycle hooks, stop check
        Mesh->>Mesh: drain: clear read inputs, move outputs through pipes
    end
    Mesh->>Mesh: AfterRun hooks
    Mesh-->>Caller: *RuntimeInfo, error
```

There is no background goroutine. The mesh runs only while `Run` runs.

## When Run stops

| Reason | Error |
|--------|-------|
| A cycle in which nothing activated | `nil` (natural stop) |
| The cycle limit is reached (`WithCyclesLimit`) | `fmesh.ErrReachedMaxAllowedCycles` |
| The time limit is exceeded (`WithTimeLimit`) | `fmesh.ErrTimeLimitExceeded` |
| The caller's context is canceled | `fmesh.ErrRunCanceled` |
| No progress (livelock) | `fmesh.ErrLivelockDetected` |
| An error or panic under `StopOnFirstErrorOrPanic` | `fmesh.ErrHitAnErrorOrPanic` |
| A panic under `StopOnFirstPanic` | `fmesh.ErrHitAPanic` |
| A drain or hook failure | the wrapped error |

The defaults are **1000 cycles** and **5 seconds**. Hitting a limit is an error that says the mesh
was stopped, not that a component failed:

<!-- snippet: running/limits#body output -->
```go
fm, err := fmesh.New("endless", fmesh.WithCyclesLimit(5))
if err != nil {
    log.Fatal(err)
}
c := echo()
if err := fm.AddComponents(c); err != nil {
    log.Fatal(err)
}
_ = c.InputByName("in").PutPayloads("ping")

ri, err := fm.Run(context.Background())
fmt.Println(err)
fmt.Println(errors.Is(err, fmesh.ErrReachedMaxAllowedCycles), ri.Cycles.Len())

// An early stop does not drain the last cycle: its outputs stay on the output ports.
fmt.Println(c.OutputByName("out").Signals().FirstPayloadOrNil())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/f4PlRqpRHNv) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/limits/main.go)</sup>

<details>
<summary>Output</summary>

```text
reached max allowed cycles
true 5
ping
```

</details>
<!-- /snippet -->

Remove the limits for a long-running mesh:

<!-- snippet: running/unlimited#body -->
```go
fm, err := fmesh.New("long-running",
    fmesh.WithUnlimitedCycles(),
    fmesh.WithUnlimitedTime(),
)
if err != nil {
    log.Fatal(err)
}
fmt.Println(fm.Name())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/zYeLovEnEW6) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/unlimited/main.go)</sup>
<!-- /snippet -->

> [!NOTE]
> **The last cycle is not drained when the run stops early.** `Run` checks whether to stop
> *before* it moves signals through pipes. So when it stops for any reason other than a natural
> stop, the outputs of the last cycle stay on the output ports (`ping` above) and never reach
> downstream inputs. See also
> [A stopping error discards its siblings' work](Caveats#a-stopping-error-discards-its-siblings-work).

### Time limit and cancellation

The time limit becomes a deadline on the context that activation functions and hooks receive.
Cancellation is cooperative and checked between cycles: a function that respects its context stops
at the deadline, a function that ignores it runs to the end, and a running cycle is never
interrupted.

<!-- snippet: running/cancel#body output -->
```go
// Cancel after the third cycle, from a hook (any goroutine could call cancel).
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

fm, err := fmesh.New("cancelable",
    fmesh.WithUnlimitedCycles(),
    fmesh.WithHooks(func(h *fmesh.Hooks) {
        h.AfterCycle(func(_ context.Context, cc *fmesh.CycleContext) error {
            if cc.Cycle.Number() == 3 {
                cancel()
            }
            return nil
        })
    }),
)
if err != nil {
    log.Fatal(err)
}
ticker, err := component.New("ticker",
    component.WithInputs("tick"),
    component.WithOutputs("tick"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return this.OutputByName("tick").PutPayloads(true)
    }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(ticker); err != nil {
    log.Fatal(err)
}
_ = ticker.LoopbackPipe("tick", "tick")
_ = ticker.InputByName("tick").PutPayloads(true)

ri, err := fm.Run(ctx)
fmt.Println(err)
fmt.Println(errors.Is(err, fmesh.ErrRunCanceled), errors.Is(err, context.Canceled), ri.Cycles.Len())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/C_ObTmgooYj) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/cancel/main.go)</sup>

<details>
<summary>Output</summary>

```text
run canceled: context canceled
true true 3
```

</details>
<!-- /snippet -->

`ErrRunCanceled` wraps `ctx.Err()`, so `errors.Is(err, context.Canceled)` works too.

## Delivering signals into a running mesh

`PutSignals` is for seeding: calling it from another goroutine while the mesh runs is a data race.
During a run, only code on the `Run` goroutine may put signals. A `BeforeCycle` hook, between
cycles, sees the drained mesh, and the signals it puts activate their components in that same cycle.
Use `PutSignalGroupsContext` there, so port hooks get the run context:

<!-- snippet: running/before-cycle#hook -->
```go
// Between cycles, a BeforeCycle hook may put signals: they activate their
// components in that same cycle.
fm, err := fmesh.New("fed", fmesh.WithHooks(func(h *fmesh.Hooks) {
    h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        if cc.Cycle.Number() > 3 {
            return nil // stop feeding: the next cycle activates nothing
        }
        in := cc.FMesh.ComponentByName("counter").InputByName("in")
        return in.PutSignalGroupsContext(ctx, signal.NewGroup(cc.Cycle.Number()))
    })
}))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/CKyuu56H6xt) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/before-cycle/main.go)</sup>
<!-- /snippet -->

<!-- snippet: running/before-cycle#body output -->
```go
counter, err := component.New("counter",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        this.State().Upsert("seen", func(old any) any {
            n, _ := old.(int)
            return n + this.InputByName("in").Signals().Len()
        })
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}

// Between cycles, a BeforeCycle hook may put signals: they activate their
// components in that same cycle.
fm, err := fmesh.New("fed", fmesh.WithHooks(func(h *fmesh.Hooks) {
    h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        if cc.Cycle.Number() > 3 {
            return nil // stop feeding: the next cycle activates nothing
        }
        in := cc.FMesh.ComponentByName("counter").InputByName("in")
        return in.PutSignalGroupsContext(ctx, signal.NewGroup(cc.Cycle.Number()))
    })
}))
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(counter); err != nil {
    log.Fatal(err)
}

ri, err := fm.Run(context.Background()) // nothing seeded: the hook does it
fmt.Println(err, ri.Cycles.Len(), counter.State().Get("seen"))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/CKyuu56H6xt) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/before-cycle/main.go)</sup>

<details>
<summary>Output</summary>

```text
<nil> 4 3
```

</details>
<!-- /snippet -->

To deliver input from **other goroutines**, use the [feed plugin](Ready-made-plugins#feed-signals-from-a-channel): it
reads a channel you own in such a hook and puts each message on input ports. The mesh never waits
for the channel: it still stops naturally when nothing activates. See
[Feeding a long-running mesh](Patterns-and-recipes#feeding-a-long-running-mesh).

## Running a mesh again

A mesh can run many times, but **one `Run` at a time**. Between runs:

| What | Between runs |
|------|--------------|
| Output ports | **Cleared** when the next `Run` starts |
| Input ports | **Kept.** Signals left by a failed or interrupted run join the next run's seed |
| `RuntimeInfo` | New for each run, numbered from cycle 1 |
| Component `State()` | **Kept**. Call `ResetState()` to start fresh |
| Metadata, hooks, plugins | Kept |

<!-- snippet: running/rerun#body output -->
```go
c, err := component.New("double",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        this.State().Upsert("runs", func(old any) any { n, _ := old.(int); return n + 1 })
        for s := range this.InputByName("in").Signals().All() {
            n, err := s.As[int]()
            if err != nil {
                return err
            }
            if err := this.OutputByName("out").PutPayloads(n * 2); err != nil {
                return err
            }
        }
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("rerun")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(c); err != nil {
    log.Fatal(err)
}
ctx := context.Background()

for _, n := range []int{1, 2} {
    _ = c.InputByName("in").PutPayloads(n)
    if _, err := fm.Run(ctx); err != nil {
        log.Fatal(err)
    }
    // Outputs are cleared when the next Run starts; state is kept.
    fmt.Println(slices.Collect(c.OutputByName("out").Signals().Payloads()), c.State().Get("runs"))
}

// To start a rerun clean after a failure, clear the inputs first.
for c := range fm.Components().All() {
    if err := c.ClearInputs(ctx); err != nil {
        log.Fatal(err)
    }
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/OqWFDRFwIKJ) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/rerun/main.go)</sup>

<details>
<summary>Output</summary>

```text
[2] 1
[4] 2
```

</details>
<!-- /snippet -->

While a `Run` is in progress, another `Run` of the same mesh, from a second goroutine or from any
hook or activation function of the running mesh, returns `fmesh.ErrAlreadyRunning` at once and
leaves the mesh alone. It does not wait. To serve one mesh from several goroutines, serialize the
calls yourself, or build one mesh per caller.

<!-- snippet: running/already-running#body output -->
```go
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
c, err := component.New("c",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(c); err != nil {
    log.Fatal(err)
}
_ = fm.SetupHooks(func(h *fmesh.Hooks) {
    h.AfterRun(func(ctx context.Context, fm *fmesh.FMesh) error {
        _, err := fm.Run(ctx) // a hook runs inside Run
        fmt.Println("from AfterRun:", err)
        return nil
    })
})
_ = c.InputByName("in").PutPayloads(1)
_, err = fm.Run(context.Background())
fmt.Println("first run:", err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/cB72K1Z_7OG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/already-running/main.go)</sup>

<details>
<summary>Output</summary>

```text
from AfterRun: mesh is already running
first run: <nil>
```

</details>
<!-- /snippet -->

## Ordering guarantees

A mesh is **deterministic**: the same input gives the same output, if your activation functions are
deterministic too. Three rules make this true:

1. **Signals on one port keep their arrival order.**
2. **When several components feed one port, they are drained in component-name order**, whatever
   order you called `AddComponents` or `PipeTo` in.
3. **The ports of one component are traversed in port-name order**: `Inputs().Signals()`, `All()`,
   flushes and every other traversal.

Here `alpha`, `bravo` and `charlie` all pipe into `sink`'s `i1`, and `sink` reads all of its inputs
at once:

<!-- snippet: running/ordering#body output -->
```go
sink, err := component.New("sink",
    component.WithInputs("i3", "i1", "i2"),
    component.WithOutputs("seen"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        // All inputs at once: port-name order, then arrival order within a port.
        return this.OutputByName("seen").PutSignalGroups(this.Inputs().Signals())
    }),
)
if err != nil {
    log.Fatal(err)
}
charlie, alpha, bravo := emitter("charlie", "c1"), emitter("alpha", "a1", "a2"), emitter("bravo", "b1")
fm, err := fmesh.New("order")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(sink, charlie, bravo, alpha); err != nil {
    log.Fatal(err)
}
_ = charlie.OutputByName("out").PipeTo(sink.InputByName("i1"))
_ = bravo.OutputByName("out").PipeTo(sink.InputByName("i1"))
_ = alpha.OutputByName("out").PipeTo(sink.InputByName("i1"))
_ = sink.InputByName("i3").PutPayloads("seeded on i3")
_ = sink.InputByName("i2").PutPayloads("seeded on i2")
for _, c := range []*component.Component{charlie, alpha, bravo} {
    _ = c.InputByName("go").PutPayloads(true)
}

if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
for s := range sink.OutputByName("seen").Signals().All() {
    fmt.Println(s.Payload())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/0ZW1Jt2VsAj) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/ordering/main.go)</sup>

<details>
<summary>Output</summary>

```text
seeded on i2
seeded on i3
a1
a2
b1
c1
```

</details>
<!-- /snippet -->

So port names decide the order when a component reads all inputs at once, or writes to several
outputs that meet downstream. Pick names whose alphabetical order is the order you want, for example
`a_header`, `b_body`, `c_footer`.

What is **not** ordered: the activation functions of one cycle run concurrently, in no particular
order. Determinism comes from how signals are collected and delivered. An activation function that
uses shared mutable state outside its ports loses the guarantee.

## Livelock detection

A mesh can activate components forever without progress: two components wait for each other, or a
join has an input port that was never wired. Nothing fails; the same cycle just repeats. F-Mesh
detects this, stops the run and names what is stuck:

<!-- snippet: running/livelock#body output -->
```go
joiner, err := component.New("joiner",
    component.WithInputs("a", "b"),
    component.WithActivationFunc(component.Sequential(
        component.RequireInputs("a", "b"),
        func(ctx context.Context, this *component.Component) error { return nil },
    )),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("stuck")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(joiner); err != nil {
    log.Fatal(err)
}
_ = joiner.InputByName("a").PutPayloads(1) // nothing is ever piped to "b"

_, err = fm.Run(context.Background())
fmt.Println(errors.Is(err, fmesh.ErrLivelockDetected))
fmt.Println(err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/5KX4P91cO1K) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/livelock/main.go)</sup>

<details>
<summary>Output</summary>

```text
true
livelock detected: no progress for 2 consecutive cycles, stopped at cycle #2. Every component that activated is waiting for inputs and no signals moved, so every following cycle would be identical to this one
  "joiner" is waiting (keeping inputs): empty input ports [b], holding signals on [a]
```

</details>
<!-- /snippet -->

Here `empty input ports [b]` is the answer: nothing was piped to `b`.

A cycle is **stalled** when all three are true:

- every component that activated was waiting for inputs,
- the number of signals on input ports is what the previous cycle left, and
- no waiting component wrote to a connected output port (those signals are sent, which is
  progress).

A component that collects input over many cycles is never flagged, because its signal count keeps
changing.

Detection assumes a waiting component decides from its inputs alone. One that waits keeping its
inputs and then proceeds because of something else (a counter in its `State()`, the clock, an
external service, a [feed](Ready-made-plugins#feed-signals-from-a-channel)) is stopped as livelocked once it has
waited for the threshold. Raise the threshold or turn detection off for such a mesh:

<!-- snippet: running/livelock-options#body -->
```go
patient, err := fmesh.New("patient", fmesh.WithLivelockThreshold(5)) // 5 stalled cycles (default 2)
if err != nil {
    log.Fatal(err)
}
unchecked, err := fmesh.New("unchecked", fmesh.WithoutLivelockDetection()) // never stop for this reason
if err != nil {
    log.Fatal(err)
}
fmt.Println(patient.Name(), unchecked.Name())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/tfzhurwUUN5) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/running/livelock-options/main.go)</sup>
<!-- /snippet -->

The reverse also holds. A waiting component's outputs are sent, so one that keeps its inputs and
writes to a connected port on every wait always looks like progress: detection never stops it, and
the run ends at the cycle or time limit. Report progress once (a flag in `State()`) or only when it
changes.

Only `ErrWaitKeepingInputs` can cause a livelock. `ErrWaitDroppingInputs` clears the inputs, so the
component has nothing to activate on in the next cycle, and the mesh stops naturally, unless what it
wrote before waiting is piped back to its own inputs.

## Errors and panics

How the mesh reacts to a failing component is set by its error handling strategy: stop on the first
error or panic (the default), stop on panics only, or ignore both. See
[Error handling](Error-handling).
