## Mesh configuration

You configure a mesh with options on `fmesh.New`. Each option starts from the defaults and
changes one setting. Anything you don't set keeps its default. See
[Scheduling rules](https://github.com/hovsep/fmesh/wiki/401.-Scheduling-rules) for how the
settings affect a run.

| Setting | Default | Options |
|---------|---------|---------|
| Error handling strategy | `StopOnFirstErrorOrPanic` | `WithErrorHandlingStrategy` (`StopOnFirstErrorOrPanic`, `StopOnFirstPanic`, `IgnoreAll`) |
| Cycles limit | 1000 | `WithCyclesLimit(n)`, `WithUnlimitedCycles()` |
| Time limit | 5s | `WithTimeLimit(d)`, `WithUnlimitedTime()` |
| Cycles history limit (cycles kept in `RuntimeInfo.Cycles`) | 1000 | `WithCyclesHistoryLimit(n)`, `WithUnlimitedCyclesHistory()` |
| Livelock threshold (stalled cycles before `ErrLivelockDetected`) | 2 | `WithLivelockThreshold(n)`, `WithoutLivelockDetection()` |
| Max concurrency (activation functions running at once) | `GOMAXPROCS` | `WithMaxConcurrency(n)`, `WithUnlimitedConcurrency()` |
| Logger (`*slog.Logger`) | discards everything | `WithLogger(l)` |

- Limits passed as numbers must be greater than 0. To remove a limit, use the `Unlimited`/`Without` option.
- Other options: `WithDescription`, `WithMeta` (one metadata entry: string, bool or number), `WithPlugins`.

```go
fm, err := fmesh.New("etl",
    fmesh.WithDescription("ETL pipeline"),
    fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll),
    fmesh.WithCyclesLimit(100),
    fmesh.WithTimeLimit(30*time.Second),
    fmesh.WithLogger(myLogger),
    fmesh.WithMeta("env", "production"),
    fmesh.WithMeta("version", 2.0),
)
```

### Identity, metadata and logging

```go
fm.Name()
fm.Description()

// Metadata mutates in place, like on components and ports
fm.Meta().Set("env", "prod").Set("priority", 1)
fm.Meta().ValueOrDefault("env", "dev")

fm.Logger() // *slog.Logger
```

### Logging

- A mesh logs with a standard library `*slog.Logger`. **By default it discards everything**, so
  fmesh writes nothing to stdout or stderr unless you pass a logger with `fmesh.WithLogger(l)`.
  Every record of the mesh logger carries the `mesh` attribute.
- Components added to the mesh **use the mesh logger**, with a `component` attribute added, so one
  handler gets every component's records and can filter them by mesh and component.
- `component.WithLogger(l)` (or `c.SetLogger(l)`) gives one component its own logger, with the
  `component` attribute added. A component logger set this way is never replaced by the mesh
  logger. A component outside a mesh, with no logger of its own, discards its records.
- fmesh logs its own run details at `slog.LevelDebug`: cycle starts, each cycle's activation
  results (with the stack of every panic in a `stack` attribute) and why the run stops. A handler
  at `LevelDebug` shows them; at `LevelInfo` and above they are skipped without being built.

```go
logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
fm, err := fmesh.New("orders", fmesh.WithLogger(logger))
fm.Logger().Debug("seeded", "orders", n) // shown only by a handler at LevelDebug

// Inside an activation function
this.Logger().InfoContext(ctx, "routing", "payload", p, "worker", i)
// level=INFO msg=routing mesh=orders component=router payload=... worker=3
```

### Bounding memory on long runs

The default limits (5 seconds, 1000 cycles) can stop a long run early; remove them as below.
`RuntimeInfo.Cycles` keeps the last 1000 cycles by default. The engine needs only the last one; the
rest is for inspection. On long runs, keep a smaller sliding window:

```go
fm, err := fmesh.New("long-running",
    fmesh.WithUnlimitedCycles(),
    fmesh.WithUnlimitedTime(),
    fmesh.WithCyclesHistoryLimit(10), // keep the 10 most recent cycles
)
```

### Activations that wait on I/O

A cycle's ready components share at most `GOMAXPROCS` goroutines. That is the fastest setting
for activation functions that compute. One that blocks (a network call, a sleep) holds its
goroutine while it waits, so the others queue behind it. When most activations wait on I/O,
raise the limit, or run every ready component at once:

```go
fm, err := fmesh.New("io-bound",
    fmesh.WithMaxConcurrency(64),   // or fmesh.WithUnlimitedConcurrency()
)
```

---

## Signals are shared

Fan-out sends the same `*Signal` to every destination. Never mutate a received payload. Make a
modified copy with `WithMeta`, `WithMetaMany`, `MapPayload` and friends. See
[Caveats](https://github.com/hovsep/fmesh/wiki/603.-Caveats#payloads-are-shared-between-destinations).

## Port lookups can return nil

See [Port lookups return nil](https://github.com/hovsep/fmesh/wiki/603.-Caveats#port-lookups-return-nil) in Caveats.

## Typed payload reads

Use `sig.As[T]()` or `sig.PayloadOrDefault(d)` (on a port: `Signals().FirstAs[T]()`) instead of a
type assertion on `Payload()`, which panics the component when an upstream component changes what
it sends. See [Reading typed payloads](https://github.com/hovsep/fmesh/wiki/201.-Signals#reading-typed-payloads).

## Put payloads directly

`PutPayloads` wraps each payload in a signal for you:

```go
err := c.InputByName("in").PutPayloads("hello", "world")
```

## Predicate helpers

Use the built-in signal predicates instead of writing closures:

```go
high := p.Signals().Filter(signal.MetaEquals("priority", "high"))
```

## Going further

For larger techniques — topologies, feedback loops, simulations, observing a running mesh — see
[Patterns & recipes](https://github.com/hovsep/fmesh/wiki/602.-Patterns-and-recipes).
