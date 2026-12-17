Ready-made plugins live in [fmesh-hub](https://github.com/hovsep/fmesh-hub). Each is its own Go
module with its own README, version and godoc. How plugins work: [Plugins](Plugins).

| Module | Level | What it does |
|--------|-------|--------------|
| [`plugins/profiler`](#profiler-time-every-component) | mesh | Times runs, cycles and each component's activations |
| [`plugins/autowire`](#autowire-pipes-by-naming-convention) | mesh | Pipes components by port-naming convention |
| [`plugins/cron`](#cron-a-job-every-n-th-cycle) | mesh | Runs jobs every N-th cycle or at given cycles |
| [`plugins/feed`](#feed-signals-from-a-channel) | mesh | Delivers signals from a channel into a running mesh |
| [`plugins/statestore`](#statestore-keep-state-in-a-store) | component | Keeps a component's `State` in a store between runs |
| [`plugins/statestore-files`](#statestore-files-state-in-files) | component | A `statestore` store backed by files |
| [`plugins/typecheck`](#typecheck-one-payload-type-per-port) | port | Refuses payloads that are not a given type |

```bash
go get github.com/hovsep/fmesh-hub/plugins/profiler  # or /autowire, /cron, /feed, /statestore, /statestore-files, /typecheck
```

> [!NOTE]
> Hub modules are versioned on their own, with tags like `plugins/profiler/v1.0.0`. Each one
> requires the fmesh release it was built against.

## profiler: time every component

`profiler.Profiler` times whole runs, single cycles and each component's activations. The
per-component numbers are its main value: a Go CPU profile of a mesh is mostly scheduler work and
barely separates one component from another.

<!-- snippet: hub/profiler#body output -->
```go
prof := profiler.New() // timing only; profiler.New(profiler.ModeAll) measures everything

fm, err := fmesh.New("mesh", fmesh.WithPlugins(prof))
if err != nil {
    log.Fatal(err)
}
parse, store := relay("parse"), relay("store")
if err := fm.AddComponents(parse, store); err != nil {
    log.Fatal(err)
}
_ = parse.OutputByName("out").PipeTo(store.InputByName("in"))

for range 3 {
    _ = parse.InputByName("in").PutPayloads("record")
    if _, err := fm.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
}

fmt.Println("runs:", prof.Runs().Count, "cycles:", prof.Cycles().Count)
for _, c := range prof.TopN(2) {
    fmt.Println(c.Component, "activations:", c.Count)
}
// prof.Report() is a printable summary of everything measured, timings included.
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/tRSkp3lr-ko) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/profiler/main.go)</sup>

<details>
<summary>Output</summary>

```text
runs: 3 cycles: 9
parse activations: 3
store activations: 3
```

</details>
<!-- /snippet -->

| Call | Returns |
|------|---------|
| `profiler.New(modes...)` | The plugin. Modes: `ModeTiming` (default), `ModeThroughput`, `ModeTimeline`, `ModeAll` |
| `Report()` | A printable summary of everything measured |
| `Runs()`, `Cycles()` | A `Stat` (`Count`, `Total`, `Min`, `Max`, `Avg()`) for whole runs and single cycles |
| `Components()`, `TopN(n)` | Per-component stats; `TopN` sorts by activation count |
| `Pipes()`, `TopNPipes(n)` | Per-pipe signal flow (`ModeThroughput`) |
| `Timeline()` | One `CycleRecord` per cycle (`ModeTimeline`); bound it with `SetTimelineLimit(n)` |
| `Reset()` | Clears every measurement |

- Every number belongs to the mesh; nothing process-wide is measured.
- Each activation runs with the `runtime/pprof` labels `fmesh.mesh` and `fmesh.component`, so you
  can focus a CPU profile on one component.

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/profiler/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/profiler).

## autowire: pipes by naming convention

Large meshes have a lot of obvious wiring: everything that keeps time gets the clock. A
forgotten pipe fails silently, because the component just never gets input. `autowire` derives
the pipes from a rule that maps an output port to the name of the input that should receive it:

<!-- snippet: hub/autowire#body output -->
```go
fm, err := fmesh.New("habitat", autowire.WithBroadcast("time"))
if err != nil {
    log.Fatal(err)
}
clock, err := component.New("clock",
    component.WithInputs("start"),
    component.WithOutputs("time"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return this.OutputByName("time").PutPayloads(1)
    }),
)
if err != nil {
    log.Fatal(err)
}

// No PipeTo calls: every output named "time" is wired to every input named "time".
if err := fm.AddComponents(clock, listener("heart"), listener("lung")); err != nil {
    log.Fatal(err)
}
fmt.Println(clock.OutputByName("time").Pipes().Len())

_ = clock.InputByName("start").PutPayloads(true)
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
for _, name := range []string{"heart", "lung"} {
    fmt.Println(fm.ComponentByName(name).OutputByName("log").Signals().FirstPayloadOrNil())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/5FoHDeKPstI) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/autowire/main.go)</sup>

<details>
<summary>Output</summary>

```text
2
heart got tick 1
lung got tick 1
```

</details>
<!-- /snippet -->

| Option | Rule |
|--------|------|
| `autowire.WithBroadcast("time")` | every output named `time` to every input named `time` |
| `autowire.WithBroadcastAs("tick", "time")` | every output named `tick` to every input named `time` |
| `autowire.WithPrefixed("env_")` | an output to the input named `<prefix><component>_<port>`, e.g. `env_sun_uvi` |
| `autowire.WithRule("name", func(source *component.Component, output *port.Port) string {...})` | your own rule; return `""` to skip |

- Wiring works **in both directions** on every arrival, so the order of `AddComponents` does not
  matter.
- One rule per plugin; pass several options for several rules. A pair matched by two rules is
  wired once.
- A component is never wired to **itself**. For a loopback, use `c.LoopbackPipe(out, in)`.
- Ports must exist **before** `AddComponents`.

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/autowire/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/autowire).

## cron: a job every N-th cycle

`cron` runs jobs between cycles: every N-th cycle (`Every`), at given cycles (`At`), or when a
predicate on the cycle number holds. `WithOffset` and `WithTimes` shift and bound a schedule.

<!-- snippet: hub/cron#schedules output -->
```go
fm, err := fmesh.New("sim", cron.WithSchedules(
    cron.Every(2, func(ctx context.Context, c *fmesh.CycleContext) error {
        fmt.Println("every 2nd cycle:", c.Cycle.Number())
        return nil
    }),
    cron.At([]int{1, 5}, func(ctx context.Context, c *fmesh.CycleContext) error {
        fmt.Println("snapshot at cycle", c.Cycle.Number())
        return nil
    }),
    cron.Every(3, func(ctx context.Context, c *fmesh.CycleContext) error {
        fmt.Println("sample:", c.Cycle.Number())
        return nil
    }, cron.WithOffset(1), cron.WithTimes(2)), // cycles 1 and 4
))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/npRxVs0ui3n) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/cron/main.go)</sup>

<details>
<summary>Output</summary>

```text
snapshot at cycle 1
sample: 1
every 2nd cycle: 2
every 2nd cycle: 4
sample: 4
snapshot at cycle 5
every 2nd cycle: 6
cycles: 7
```

</details>
<!-- /snippet -->

> [!TIP]
> A schedule does not keep the mesh alive: the mesh still stops when a cycle activates nothing.
> The program behind this snippet uses a countdown component for that.

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/cron/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/cron).

## feed: signals from a channel

`feed` delivers signals into a **running** mesh. Before each cycle it reads one message from a
channel and puts its signals on the named ports. A message is atomic: every delivery in it lands
at the same cycle boundary, or none does.

<!-- snippet: hub/feed#feed -->
```go
ch := make(chan feed.Message, 8)
fm, err := fmesh.New("server", feed.WithChannel(ch))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2VPrMiPkwY9) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/feed/main.go)</sup>
<!-- /snippet -->

<!-- snippet: hub/feed#send output -->
```go
ch <- feed.PutPayloads("parser", "raw", "get /")
ch <- feed.PutPayloads("parser", "raw", "get /health")
ch <- feed.Message{ // several deliveries land at the same cycle boundary
    {Component: "parser", Port: "raw", Signals: signal.NewGroup("post /a")},
    {Component: "parser", Port: "raw", Signals: signal.NewGroup("post /b")},
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2VPrMiPkwY9) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/feed/main.go)</sup>

<details>
<summary>Output</summary>

```text
cycles: 4
[GET / GET /HEALTH POST /A POST /B]
```

</details>
<!-- /snippet -->

- The mesh never waits for the channel. With nothing to do it stops as usual, and messages sent
  later wait for the next `Run`. To keep a mesh alive between messages, see
  [Feeding a long-running mesh](Patterns-and-recipes#feeding-a-long-running-mesh).
- Options: read every N-th cycle, batch size (`WithBatch(0)` drains the channel), read timeout.

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/feed/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/feed).

## statestore: keep state in a store

`statestore` loads a component's `State` from a store before each activation and commits it after
a successful one. A new mesh with the same component then picks up where the last one stopped.
The scope is mesh name plus component name.

<!-- snippet: hub/statestore output -->
```go
// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/hovsep/fmesh"
    "github.com/hovsep/fmesh-hub/plugins/statestore"
    "github.com/hovsep/fmesh/component"
)

// newCounter builds the same component in every "process": same name, same store.
func newCounter(store statestore.Store) *component.Component {
    c, err := component.New("counter",
        component.WithInputs("in"),
        component.WithInitialState(func(s component.State) { s.Set("count", 0) }),
        statestore.WithStore(store), // stored values win over the initial state
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            this.State().Upsert("count", func(old any) any {
                return old.(int) + this.InputByName("in").Signals().Len()
            })
            return nil
        }),
    )
    if err != nil {
        log.Fatal(err)
    }
    return c
}

func run(store statestore.Store, events ...any) {
    fm, err := fmesh.New("app")
    if err != nil {
        log.Fatal(err)
    }
    c := newCounter(store)
    if err := fm.AddComponents(c); err != nil {
        log.Fatal(err)
    }
    _ = c.InputByName("in").PutPayloads(events...)
    if _, err := fm.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
    fmt.Println("count:", c.State().Get("count"))
}


func main() {
    store := statestore.NewMemory()

    run(store, "a", "b") // a fresh mesh, a fresh component...
    run(store, "c")      // ...picks up where the last one stopped
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/jhvlmdDhKvS) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/statestore/main.go)</sup>

<details>
<summary>Output</summary>

```text
count: 2
count: 3
```

</details>
<!-- /snippet -->

- `statestore.NewMemory()` is the store for tests and one process. Implement `statestore.Store`
  for anything else, or use [statestore-files](#statestore-files-state-in-files).
- Values are encoded with `statestore.Gob()` by default, so stored types must be gob-encodable; `WithCodec` swaps it.
- A failed activation commits nothing and rolls `State` back to the last committed values.

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/statestore/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/statestore).

## statestore-files: state in files

A `statestore` store that keeps each scope in one file in a directory:

<!-- snippet: hub/statestore-files#decl -->
```go
func run(dir string, events ...any) {
    fm, err := fmesh.New("app")
    if err != nil {
        log.Fatal(err)
    }
    c, err := component.New("counter",
        component.WithInputs("in"),
        files.WithStore(dir), // State in dir, one file per mesh/component
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            this.State().Upsert("count", func(old any) any {
                n, _ := old.(int)
                return n + this.InputByName("in").Signals().Len()
            })
            return nil
        }),
    )
    if err != nil {
        log.Fatal(err)
    }
    if err := fm.AddComponents(c); err != nil {
        log.Fatal(err)
    }
    _ = c.InputByName("in").PutPayloads(events...)
    if _, err := fm.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
    fmt.Println("count:", c.State().Get("count"))
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/SyB4MZfE5G3) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/statestore-files/main.go)</sup>
<!-- /snippet -->

<!-- snippet: hub/statestore-files#body output -->
```go
dir, err := os.MkdirTemp("", "state")
if err != nil {
    log.Fatal(err)
}
defer os.RemoveAll(dir)

run(dir, "a", "b")
run(dir, "c") // as if the process had restarted

entries, _ := os.ReadDir(dir)
for _, e := range entries {
    fmt.Println(e.Name())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/SyB4MZfE5G3) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/statestore-files/main.go)</sup>

<details>
<summary>Output</summary>

```text
count: 2
count: 3
app%2Fcounter.json
```

</details>
<!-- /snippet -->

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/statestore-files/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/statestore-files).

## typecheck: one payload type per port

`typecheck.WithType[T]()` is a port option that refuses any payload that is not a `T`. The whole
batch is rolled back and the error names the port and the signal:

<!-- snippet: hub/typecheck#body output -->
```go
producer, err := component.New("producer",
    component.WithInputs("go"),
    component.WithOutputs("n"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return this.OutputByName("n").PutPayloads(1, "two")
    }),
)
if err != nil {
    log.Fatal(err)
}
consumer, err := component.New("consumer",
    component.WithInput("n", typecheck.WithType[int]()), // refuses anything but int
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("typed")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(producer, consumer); err != nil {
    log.Fatal(err)
}
_ = producer.OutputByName("n").PipeTo(consumer.InputByName("n"))
_ = producer.InputByName("go").PutPayloads(true)

_, err = fm.Run(context.Background())
fmt.Println(err)
fmt.Println(errors.Is(err, typecheck.ErrUnexpectedType), consumer.InputByName("n").HasSignals())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/5K4CcXn1fxl) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/hub/typecheck/main.go)</sup>

<details>
<summary>Output</summary>

```text
failed to drain: failed to flush outputs of component "producer": failed to flush output port "n": onSignalsAdded hook failed: port consumer.n: signal 1: unexpected payload type: got string, want int
true false
```

</details>
<!-- /snippet -->

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/typecheck/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/typecheck).
