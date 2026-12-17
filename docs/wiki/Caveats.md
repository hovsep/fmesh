Known trade-offs. None is a bug waiting for a fix: each follows from a design choice, and each is
easy to avoid once you know it.

## Outputs written before a wait are sent

Waiting does not undo an activation. What a component wrote to its outputs before it returned a
wait sentinel is flushed in that cycle's drain, like the outputs of any other activation. This
joiner waits once for `b`, so it logs `"attempt"` twice:

<!-- snippet: caveats/wait-output#leaky -->
```go
c, err := component.New("joiner",
    component.WithInputs("a", "b"),
    component.WithOutputs("log", "out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        if err := this.OutputByName("log").PutPayloads("attempt"); err != nil {
            return err
        }
        if !this.Inputs().AllHaveSignals() {
            return component.ErrWaitKeepingInputs // "attempt" is sent anyway
        }
        return this.OutputByName("out").PutPayloads("done")
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/ExXN3glpe18) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/wait-output/main.go)</sup>
<!-- /snippet -->

<!-- snippet: caveats/wait-output#body output -->
```go
c, err := component.New("joiner",
    component.WithInputs("a", "b"),
    component.WithOutputs("log", "out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        if err := this.OutputByName("log").PutPayloads("attempt"); err != nil {
            return err
        }
        if !this.Inputs().AllHaveSignals() {
            return component.ErrWaitKeepingInputs // "attempt" is sent anyway
        }
        return this.OutputByName("out").PutPayloads("done")
    }),
)
if err != nil {
    log.Fatal(err)
}
feeder, err := component.New("feeder",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
    }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(c, feeder); err != nil {
    log.Fatal(err)
}
_ = feeder.OutputByName("out").PipeTo(c.InputByName("b")) // b arrives one cycle later
_ = c.InputByName("a").PutPayloads(1)
_ = feeder.InputByName("in").PutPayloads(2)
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
// "log" has no pipe, so what was written to it stays there.
fmt.Println(slices.Collect(c.OutputByName("log").Signals().Payloads()))
fmt.Println(slices.Collect(c.OutputByName("out").Signals().Payloads()))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/ExXN3glpe18) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/wait-output/main.go)</sup>

<details>
<summary>Output</summary>

```text
[attempt attempt]
[done]
```

</details>
<!-- /snippet -->

That is the point when you want to report progress while waiting. Otherwise **decide first, then
write**: return the wait before any `PutPayloads`. When the condition is "these ports all have
signals", `component.Sequential(component.RequireInputs("a", "b"), work)` does exactly that.

> [!WARNING]
> A component that keeps its inputs and writes on every wait is never seen as livelocked, so the
> run ends at the cycle or time limit instead of with `ErrLivelockDetected`. Report once (a flag
> in `State()`) or only on change.

## Payloads are shared between destinations

Fan-out gives the **same `*Signal`** to every destination, and the destinations run concurrently.
Nothing copies the payload: two components that change a received map race on the same map.
Copying on every pipe would make fan-out cost grow with the data, and an `any` payload has no
`Clone()`.

**Rule:** treat what you receive as read-only, and build new signals from it:

<!-- snippet: caveats/shared-payload#clone output -->
```go
m, err := received.As[map[string]int]()
if err != nil {
    log.Fatal(err)
}
next := maps.Clone(m) // your copy: never change what you received
next["n"]++
reply := signal.New(next)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/RrKvGuDQpjI) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/shared-payload/main.go)</sup>

<details>
<summary>Output</summary>

```text
received: map[n:1] sent: map[n:2]
```

</details>
<!-- /snippet -->

A payload with one destination is safe today. Don't change it anyway: a pipe added later turns it
into a race with no other code change. Run tests with `-race`.

## A stopping error discards its siblings' work

Under `StopOnFirstErrorOrPanic` (the default), the mesh checks whether to stop **before** it
drains. If one component fails and three succeed in the same cycle, the three outputs are never
flushed. Draining first would push a failed cycle's partial data downstream.

When partial progress matters more than a clean stop, use `fmesh.IgnoreAll` and handle failures
yourself: in `RuntimeInfo`, in an `AfterActivation` hook, or through an
[error side-channel](Patterns-and-recipes#error-side-channels). Strategies:
[Error handling](Error-handling).

## Piping twice delivers twice

`PipeTo` does not check for an existing pipe. Piping the same output to the same input twice
creates two pipes, and every signal arrives **twice**. A pipe is an edge, and two edges carry two
copies. Check first when the wiring code can run more than once:

<!-- snippet: caveats/pipe-twice#check -->
```go
// Check first when the wiring code can run more than once.
pipeOnce := func(out, in *port.Port) error {
    if out.Pipes().Any(func(p *port.Port) bool { return p == in }) {
        return nil
    }
    return out.PipeTo(in)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/YV9RuzsopXH) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/pipe-twice/main.go)</sup>
<!-- /snippet -->

<!-- snippet: caveats/pipe-twice#body output -->
```go
a, err := component.New("a", component.WithOutputs("out"))
if err != nil {
    log.Fatal(err)
}
b, err := component.New("b", component.WithInputs("in"))
if err != nil {
    log.Fatal(err)
}
out, in := a.OutputByName("out"), b.InputByName("in")

_ = out.PipeTo(in)
_ = out.PipeTo(in) // a second edge: every signal now arrives twice
fmt.Println("pipes:", out.Pipes().Len())
_ = out.UnpipeAll(in) // removes every pipe from out to in

// Check first when the wiring code can run more than once.
pipeOnce := func(out, in *port.Port) error {
    if out.Pipes().Any(func(p *port.Port) bool { return p == in }) {
        return nil
    }
    return out.PipeTo(in)
}
_ = pipeOnce(out, in)
_ = pipeOnce(out, in)
fmt.Println("pipes:", out.Pipes().Len())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/YV9RuzsopXH) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/pipe-twice/main.go)</sup>

<details>
<summary>Output</summary>

```text
pipes: 2
pipes: 1
```

</details>
<!-- /snippet -->

## A failed run leaves its inputs behind

When a run stops early, the inputs of its last cycle are not cleared. The next `Run` starts with
them, together with anything you seed. Clear the inputs first when a rerun must start clean:
[Running a mesh again](Running-a-mesh#running-a-mesh-again).

## Run history holds the last 1000 cycles

`RuntimeInfo.Cycles` keeps the last **1000** cycles by default. That equals the default cycle
limit, so a run on the default config loses nothing. A longer run keeps only its latest 1000
cycles; cycle numbers still count from 1. `fmesh.WithUnlimitedCyclesHistory()` keeps every cycle,
and an `AfterCycle` hook sees every cycle without keeping it: [Configuration](Configuration).

There is no backpressure either. Signals stay in memory for the whole run, so memory grows with
the data you feed in.

## The structure is frozen while the mesh runs

From `BeforeRun` to `AfterRun`, every call that changes the structure fails with
`fmesh.ErrStructureLocked` and changes nothing: adding or removing components and ports, piping,
unpiping, and `SetupHooks` on the mesh, a component or a port. That holds for activation
functions, hooks and other goroutines alike.

<!-- snippet: caveats/locked#body output -->
```go
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
grower, err := component.New("grower",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        extra, err := component.New("extra",
            component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
        )
        if err != nil {
            return err
        }
        err = fm.AddComponents(extra) // during Run: refused, nothing changes
        fmt.Println(errors.Is(err, fmesh.ErrStructureLocked))
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(grower); err != nil {
    log.Fatal(err)
}
_ = grower.InputByName("in").PutPayloads(1)
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
fmt.Println("components:", fm.Components().Len())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/cxrIMEZT0TL) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/locked/main.go)</sup>

<details>
<summary>Output</summary>

```text
true
components: 1
```

</details>
<!-- /snippet -->

It is a guard, not synchronization: a change from another goroutine that races the very start of
`Run` is still a data race. Build or change the mesh before `Run` or between runs. A mesh an
activation function builds and runs for itself is its own mesh and is not locked.

## The time limit does not interrupt a component

Cancellation is cooperative. The time limit becomes a deadline on the context passed to
activation functions, and the mesh checks it between cycles. Go cannot stop a goroutine, so an
activation function that ignores `ctx` runs past the limit and blocks the mesh until it returns.
In slow or blocking code, pass `ctx` on (`http.NewRequestWithContext`) or select on it:

<!-- snippet: caveats/ctx#select -->
```go
slow, err := component.New("slow",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        select {
        case <-time.After(time.Minute): // the slow work
            return nil
        case <-ctx.Done(): // the time limit or a canceled run
            return ctx.Err()
        }
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/FuOAJLs3Uot) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/ctx/main.go)</sup>
<!-- /snippet -->

<!-- snippet: caveats/ctx#body output -->
```go
slow, err := component.New("slow",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        select {
        case <-time.After(time.Minute): // the slow work
            return nil
        case <-ctx.Done(): // the time limit or a canceled run
            return ctx.Err()
        }
    }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("mesh", fmesh.WithTimeLimit(50*time.Millisecond))
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(slow); err != nil {
    log.Fatal(err)
}
_ = slow.InputByName("in").PutPayloads(1)

start := time.Now()
_, err = fm.Run(context.Background())
fmt.Println("returned within a second:", time.Since(start) < time.Second)
fmt.Println(errors.Is(err, fmesh.ErrTimeLimitExceeded))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/FuOAJLs3Uot) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/ctx/main.go)</sup>

<details>
<summary>Output</summary>

```text
returned within a second: true
true
```

</details>
<!-- /snippet -->

## Port lookups return nil

`ComponentByName`, `InputByName`, `OutputByName` and `Collection.ByName` return `nil` for an
unknown name, with no error. A method on a nil port panics with `port.ErrNilPort`. Inside an
activation function the panic becomes an `ActivationCodePanicked` result, and `errors.Is` finds
the sentinel in the run error:

<!-- snippet: caveats/nil-port#body output -->
```go
typo, err := component.New("typo",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return this.OutputByName("outt").PutPayloads(1) // the port is "out"
    }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(typo); err != nil {
    log.Fatal(err)
}
_ = typo.InputByName("in").PutPayloads(1)

_, err = fm.Run(context.Background())
fmt.Println(errors.Is(err, port.ErrNilPort))
fmt.Println(err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/JjeZdTNlzMY) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/caveats/nil-port/main.go)</sup>

<details>
<summary>Output</summary>

```text
true
f-mesh hit an error or panic and will be stopped, cycle # 1, activation panics: component typo has activation error: panicked: port is nil: InputByName, OutputByName and Collection.ByName return nil for a name no port has
```

</details>
<!-- /snippet -->

- The message cannot name the port: a nil pointer has no name. Check the string you passed.
- Outside an activation function (setup code) it panics outright. A nil component from
  `ComponentByName` panics with a plain nil pointer dereference.
- `PipeTo` is different: it returns `ErrNilPort` as a normal error.

Keep port names in constants, check for `nil` when a name is not a constant, and prefer the
helpers that report the bad name: `component.RequireInputs`, `component.Pipeline`,
`port.MultiPipe`, `port.MultiForward`.

## What is *not* a caveat

- **A mesh with no seeded inputs does nothing.** Components activate only when an input has
  signals; there are no source components. Seed an input to start:
  [Running a mesh](Running-a-mesh).
- **Hitting a limit returns an error.** `ErrReachedMaxAllowedCycles` and `ErrTimeLimitExceeded`
  mean the mesh was stopped, not that a component failed. Tell them apart with `errors.Is`.
  `ErrLivelockDetected` usually means a missing pipe; its message names the stuck components.
