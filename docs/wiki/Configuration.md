You configure a mesh with options on `fmesh.New`. Each option starts from the defaults and changes
one setting; anything you do not set keeps its default.

## Mesh options

| Setting | Default | Options |
|---------|---------|---------|
| Error handling strategy | `StopOnFirstErrorOrPanic` | `WithErrorHandlingStrategy(s)`: `StopOnFirstErrorOrPanic`, `StopOnFirstPanic`, `IgnoreAll`. See [Error handling](Error-handling#error-handling-strategies) |
| Cycles limit | 1000 | `WithCyclesLimit(n)`, `WithUnlimitedCycles()` |
| Time limit | 5s | `WithTimeLimit(d)`, `WithUnlimitedTime()` |
| Cycles history (cycles kept in `RuntimeInfo.Cycles`) | 1000 | `WithCyclesHistoryLimit(n)`, `WithUnlimitedCyclesHistory()` |
| Livelock threshold (stalled cycles before `ErrLivelockDetected`) | 2 | `WithLivelockThreshold(n)`, `WithoutLivelockDetection()` |
| Max concurrency (activation functions running at once) | `GOMAXPROCS` | `WithMaxConcurrency(n)`, `WithUnlimitedConcurrency()` |
| Logger (`*slog.Logger`) | discards everything | `WithLogger(l)` |
| Description | `""` | `WithDescription(text)` |
| Metadata | empty | `WithMeta(key, value)`, one entry per option |
| Hooks | the two [default hooks](Hooks#mesh-hooks) | `WithHooks(func(*fmesh.Hooks))` |
| Plugins | none | `WithPlugins(plugins...)`, and the [hub plugins](Ready-made-plugins)' own options |

<!-- snippet: configuration/options#body output -->
```go
fm, err := fmesh.New("etl",
    fmesh.WithDescription("ETL pipeline"),
    fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll),
    fmesh.WithCyclesLimit(100),
    fmesh.WithTimeLimit(30*time.Second),
    fmesh.WithMaxConcurrency(8),
    fmesh.WithMeta("env", "production"),
    fmesh.WithMeta("version", 2.0),
)
if err != nil {
    log.Fatal(err)
}
fmt.Println(fm.Name(), "-", fm.Description())

// Metadata mutates in place, like on components and ports.
fm.Meta().Set("priority", 1)
fmt.Println(fm.Meta().All())

// Limits must be positive: use the Unlimited or Without option instead of 0.
_, err = fmesh.New("bad", fmesh.WithCyclesLimit(0))
fmt.Println(err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/YwAZYgfGudL) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/configuration/options/main.go)</sup>

<details>
<summary>Output</summary>

```text
etl - ETL pipeline
map[env:production priority:1 version:2]
fmesh "bad" option failed: cycles limit must be greater than 0, use WithUnlimitedCycles() to remove the limit
```

</details>
<!-- /snippet -->

Limits passed as numbers must be greater than 0: to remove a limit, use the `Unlimited` or `Without`
option.

## Logging

- A mesh logs with a standard library `*slog.Logger`. **By default it discards everything**, so
  F-Mesh writes nothing to stdout or stderr unless you pass a logger with `fmesh.WithLogger(l)`.
  Every record of the mesh logger carries the `mesh` attribute.
- Components added to the mesh **use the mesh logger**, with a `component` attribute, so one
  handler gets every component's records and can filter them by mesh and component.
- `component.WithLogger(l)` (or `c.SetLogger(l)`) gives one component its own logger, with the
  `component` attribute added. A logger set this way is never replaced by the mesh logger. A
  component outside a mesh with no logger of its own discards its records.
- F-Mesh logs its own run details at `slog.LevelDebug`: cycle starts, each cycle's activation
  results (with the stack of every panic in a `stack` attribute) and why the run stopped. A handler
  at `LevelDebug` shows them; at `LevelInfo` and above they are skipped without being built.

<!-- snippet: configuration/logging#body output -->
```go
logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
    Level:       slog.LevelInfo, // LevelDebug also shows fmesh's own run details
    ReplaceAttr: noTime,
}))

fm, err := fmesh.New("orders", fmesh.WithLogger(logger))
if err != nil {
    log.Fatal(err)
}
router, err := component.New("router",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        for p := range this.InputByName("in").Signals().Payloads() {
            this.Logger().InfoContext(ctx, "routing", "payload", p)
        }
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(router); err != nil { // the component now uses the mesh logger
    log.Fatal(err)
}

fm.Logger().Info("seeded", "orders", 2)
_ = router.InputByName("in").PutPayloads("order#1", "order#2")
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/W3T-511ifg9) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/configuration/logging/main.go)</sup>

<details>
<summary>Output</summary>

```text
level=INFO msg=seeded mesh=orders orders=2
level=INFO msg=routing mesh=orders component=router payload=order#1
level=INFO msg=routing mesh=orders component=router payload=order#2
```

</details>
<!-- /snippet -->

## Bounding memory on long runs

The default limits (5 seconds, 1000 cycles) stop a long run early; remove them. `RuntimeInfo.Cycles`
keeps the last 1000 cycles by default. The engine needs only the last one; the rest is for
[inspection](Inspecting-a-run). On long runs, keep a smaller window:

<!-- snippet: configuration/history#body output -->
```go
fm, err := fmesh.New("long-running",
    fmesh.WithUnlimitedCycles(),
    fmesh.WithCyclesHistoryLimit(10), // keep the 10 most recent cycles
)
if err != nil {
    log.Fatal(err)
}
countdown, err := component.New("countdown",
    component.WithInputs("n"),
    component.WithOutputs("n"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        n, err := this.InputByName("n").Signals().FirstAs[int]()
        if err != nil || n == 0 {
            return err
        }
        return this.OutputByName("n").PutPayloads(n - 1)
    }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(countdown); err != nil {
    log.Fatal(err)
}
_ = countdown.LoopbackPipe("n", "n")
_ = countdown.InputByName("n").PutPayloads(5000)

ri, err := fm.Run(context.Background())
if err != nil {
    log.Fatal(err)
}
fmt.Println(ri.Cycles.Len(), ri.Cycles.First().Number(), ri.Cycles.Last().Number())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/pdBGYwuUfBp) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/configuration/history/main.go)</sup>

<details>
<summary>Output</summary>

```text
10 4993 5002
```

</details>
<!-- /snippet -->

Cycle numbers keep counting from 1, so the oldest cycle kept is not cycle 1. To see every cycle
without keeping it, use an [`AfterCycle` hook](Hooks#mesh-hooks).

There is no backpressure: port buffers are unbounded, and signals stay in memory until they are
consumed.

## Activations that wait on I/O

A cycle's ready components share at most `GOMAXPROCS` goroutines. That is the fastest setting for
activation functions that compute. One that blocks (a network call, a sleep) holds its goroutine
while it waits, so the others queue behind it. When most activations wait on I/O, raise the limit,
or run every ready component at once:

<!-- snippet: configuration/io-bound#body output -->
```go
// Every ready component sleeps 100ms, as if it waited on the network.
fm, err := fmesh.New("io-bound", fmesh.WithUnlimitedConcurrency()) // or WithMaxConcurrency(64)
if err != nil {
    log.Fatal(err)
}
for i := range 50 {
    c, err := component.New(fmt.Sprintf("call%02d", i),
        component.WithInputs("in"),
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            select {
            case <-time.After(100 * time.Millisecond):
                return nil
            case <-ctx.Done():
                return ctx.Err()
            }
        }),
    )
    if err != nil {
        log.Fatal(err)
    }
    if err := fm.AddComponents(c); err != nil {
        log.Fatal(err)
    }
    _ = c.InputByName("in").PutPayloads(i)
}

ri, err := fm.Run(context.Background())
if err != nil {
    log.Fatal(err)
}
// All 50 wait at the same time: about 100ms, not 50 × 100ms / GOMAXPROCS.
fmt.Println(ri.Duration() < time.Second)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/5DsWGUzjbup) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/configuration/io-bound/main.go)</sup>

<details>
<summary>Output</summary>

```text
true
```

</details>
<!-- /snippet -->

> [!CAUTION]
> With a bounded pool, two activations of the same cycle that **block on each other** (one waits
> for a channel the other writes) deadlock when the pool is smaller than the number of ready
> components. Components should talk through ports, not channels; if they must not, use
> `WithUnlimitedConcurrency()`.

## Shortcuts worth knowing

- **Put payloads directly.** `PutPayloads("a", "b")` wraps each payload in a signal for you.
- **Use the predicate helpers**, `signal.MetaEquals`, `signal.HasMeta` and friends, instead of
  writing closures. See [Predicates](Signals#predicates).
- **Read payloads with `As[T]()`**, not a type assertion on `Payload()`, which panics when an
  upstream component changes what it sends. See [Reading typed payloads](Signals#reading-typed-payloads).
- **Wire with `port.MultiPipe`** and read with `component.RequireInputs`: both name a bad port
  instead of failing later. See [Port lookups return nil](Caveats#port-lookups-return-nil).
