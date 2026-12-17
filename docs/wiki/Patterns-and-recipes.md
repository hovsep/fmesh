Proven ways to structure a mesh. The other pages explain how each part works; this one shows how
the parts fit together. Every recipe is a whole program: ▶ runs it.

## Topology

### Linear pipeline with a builder

For a chain of similar stages, don't wire each pipe by hand. Write a builder that pipes stage *N*
to stage *N+1* and tags each component with its `stage`:

<!-- snippet: patterns/pipeline#builder -->
```go
func buildPipeline(name string, stages ...*component.Component) (*fmesh.FMesh, error) {
    for i, c := range stages {
        c.Meta().Set("stage", strconv.Itoa(i+1))
        if i > 0 {
            if err := stages[i-1].OutputByName("out").PipeTo(c.InputByName("in")); err != nil {
                return nil, err
            }
        }
    }
    fm, err := fmesh.New(name)
    if err != nil {
        return nil, err
    }
    return fm, fm.AddComponents(stages...)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/icvv7BVnruI) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/pipeline/main.go)</sup>
<!-- /snippet -->

The `stage` entry finds the entry point by role, not by name:

<!-- snippet: patterns/pipeline#entry output -->
```go
// Find the entry point by role, not by name.
first := fm.Components().Find(func(c *component.Component) bool {
    return c.Meta().ValueIs("stage", "1")
})
_ = first.InputByName("in").PutPayloads("  hello mesh ")
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/icvv7BVnruI) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/pipeline/main.go)</sup>

<details>
<summary>Output</summary>

```text
HELLO MESH!
```

</details>
<!-- /snippet -->

### Fan-in and reduce

When many producers pipe into **one input port**, the port collects one signal per producer per
cycle. The consumer reads the whole group and reduces it:

<!-- snippet: patterns/fan-in#reduce output -->
```go
lowest, err := component.New("lowest",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        in := this.InputByName("in").Signals() // one signal per producer per cycle
        readings := make([]float64, 0, in.Len())
        for sig := range in.All() {
            readings = append(readings, sig.Float64OrDefault(0))
        }
        fmt.Println(len(readings), "readings, lowest:", slices.Min(readings)) // or sum, average, majority vote
        return nil
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/VtiGH-dvtXZ) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/fan-in/main.go)</sup>

<details>
<summary>Output</summary>

```text
3 readings, lowest: 19
```

</details>
<!-- /snippet -->

This models shared-medium effects well: arbitration, interference, voting. If a component expects
exactly one signal, check it: `Signals().Len() > 1` usually means a wiring bug.

### Content-based routing

Give the router one output per destination and decide per signal. Metadata makes a good routing
key:

<!-- snippet: patterns/routing#router output -->
```go
router, err := component.New("router",
    component.WithInputs("in"),
    component.WithOutputs("passed", "dropped"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        for sig := range this.InputByName("in").Signals().All() {
            out := "passed"
            if sig.Meta().ValueIs("genre", "pop") {
                out = "dropped"
            }
            if err := this.OutputByName(out).PutSignals(sig); err != nil {
                return err
            }
        }
        return nil
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/ZEcKM7yXqU6) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/routing/main.go)</sup>

<details>
<summary>Output</summary>

```text
passed: [Paranoid So What]
dropped: [Toxic]
```

</details>
<!-- /snippet -->

`port.ForwardWithFilter(ctx, src, dst, predicate)` says the same for one destination:
see [Ports](Ports).

### Broadcast bus

A star: every node talks to every other node through a central bus. Wire each node both ways
(`node.tx → bus.rx`, `bus.tx → node.rx`); the bus forwards `rx` to `tx` with
`port.ForwardSignals`. Every node receives everything and keeps what is addressed to it, by an
address in its state or in signal metadata. Adding a node never changes existing wiring.

### Load balancer

[Indexed ports](Components#indexed-ports) give a numbered port per worker. State holds the
round-robin cursor, so distribution stays fair across many `Run` calls:

<!-- snippet: patterns/load-balancer#lb output -->
```go
func newBalancer() *component.Component {
    lb, err := component.New("lb",
        component.WithInputs("in"),
        component.WithOutputs("out"),
        component.WithIndexedOutputs("downstream", 0, workers-1), // to workers
        component.WithIndexedInputs("upstream", 0, workers-1),    // from workers
        component.WithInitialState(func(s component.State) { s.Set("next", 0) }),
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            next := this.State().GetOrDefault("next", 0).(int)
            for sig := range this.InputByName("in").Signals().All() {
                out := fmt.Sprintf("downstream%d", next%workers)
                next++
                if err := this.OutputByName(out).PutSignals(sig); err != nil {
                    return err
                }
            }
            this.State().Set("next", next)
            // Collect the workers' answers into the single output.
            for i := range workers {
                in := this.InputByName(fmt.Sprintf("upstream%d", i))
                if err := port.ForwardSignals(ctx, in, this.OutputByName("out")); err != nil {
                    return err
                }
            }
            return nil
        }),
    )
    if err != nil {
        log.Fatal(err)
    }
    return lb
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/tesMN0QWCMX) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/load-balancer/main.go)</sup>

<details>
<summary>Output</summary>

```text
job1 by worker0
job4 by worker0
job2 by worker1
job3 by worker2
```

</details>
<!-- /snippet -->

## Feedback loops and generators

### Generator via loopback

A component whose outputs feed its own inputs becomes an iterative process. Cycles drive the
iteration, and the loop state travels through the ports:

<!-- snippet: patterns/fibonacci#loop -->
```go
_ = gen.LoopbackPipe("o_prev", "i_prev")
_ = gen.LoopbackPipe("o_cur", "i_cur")

// Seed the loop before Run.
_ = gen.InputByName("i_prev").PutPayloads(0)
_ = gen.InputByName("i_cur").PutPayloads(1)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/bDFWKVPlvkF) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/fibonacci/main.go)</sup>
<!-- /snippet -->

A loop runs only while signals keep arriving. There is no "stop" call: a component ends the loop
**by not emitting into it**.

<!-- snippet: patterns/fibonacci#gen output -->
```go
gen, err := component.New("fibonacci",
    component.WithInputs("i_prev", "i_cur"),
    component.WithOutputs("o_prev", "o_cur"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        prev, err := this.InputByName("i_prev").Signals().FirstAs[int]()
        if err != nil {
            return err
        }
        cur, err := this.InputByName("i_cur").Signals().FirstAs[int]()
        if err != nil {
            return err
        }
        fmt.Print(cur, " ")
        next := prev + cur
        if next > 100 {
            return nil // no output: no next activation, the mesh stops
        }
        if err := this.OutputByName("o_prev").PutPayloads(cur); err != nil {
            return err
        }
        return this.OutputByName("o_cur").PutPayloads(next)
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/bDFWKVPlvkF) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/fibonacci/main.go)</sup>

<details>
<summary>Output</summary>

```text
1 1 2 3 5 8 13 21 34 55 89 
cycles: 12
```

</details>
<!-- /snippet -->

This rule covers every cyclic topology. A loop that always emits runs until the cycle or time
limit; the default limits are a safety net while you develop.

- **Kick-start port.** When a loop needs a one-time trigger, give one component a `bootstrap`
  input, seed it before `Run`, and branch on `this.InputByName("bootstrap").HasSignals()`.
- **Heartbeat and countdown.** A component that re-emits into its own loopback activates every
  cycle: a watchdog, a timer, a startup sequence. Seed `N` and re-emit `N-1` while it is positive
  to run for exactly N cycles (see [Pipes](Pipes)).
- **Every N-th cycle** of a mesh that is already busy: the
  [cron plugin](Ready-made-plugins#cron-a-job-every-n-th-cycle).

### Breaking a cycle of dependencies

If A needs B's output *and* B needs A's, neither can go first within one tick. The fix: the
stateful side **publishes its stored value first**, then folds the new inputs into state for the
next tick. That costs one tick of latency. Components of one cycle run concurrently, so never rely
on their order instead.

## Driving a mesh over time

### One mesh, many runs

`Run` cycles until no component activates, then returns. The mesh object survives: state persists,
unconsumed inputs persist, and outputs are cleared at the start of the next `Run`. So a long-lived
program can loop: put inputs, `Run`, read outputs, repeat.

<!-- snippet: patterns/many-runs#loop output -->
```go
for _, job := range []int{1, 2, 3} {
    _ = double.InputByName("in").PutPayloads(job)
    if _, err := fm.Run(ctx); err != nil {
        log.Fatal(err)
    }
    fmt.Println(job, "->", double.OutputByName("out").Signals().FirstPayloadOrNil())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/9gnIwhIMvFV) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/many-runs/main.go)</sup>

<details>
<summary>Output</summary>

```text
1 -> 2
2 -> 4
3 -> 6
```

</details>
<!-- /snippet -->

### Tick-driven simulation

For discrete-time simulations, make the tick a signal. A `BeforeRun` hook puts it into a clock
component, and pipes deliver it to every component that needs time. One `Run` is one tick:

<!-- snippet: patterns/tick#hook output -->
```go
seq := 0
fm, err := fmesh.New("sim", fmesh.WithHooks(func(h *fmesh.Hooks) {
    h.BeforeRun(func(ctx context.Context, mesh *fmesh.FMesh) error {
        seq++
        tick := signal.New("tick").WithMeta("seq", float64(seq)).WithMeta("delta_t_ms", 10.0)
        return mesh.ComponentByName("clock").InputByName("ctl").PutSignals(tick)
    })
}))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/GBsSeXjN6mz) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/tick/main.go)</sup>

<details>
<summary>Output</summary>

```text
tick 1 dt 10 ms
tick 2 dt 10 ms
tick 3 dt 10 ms
```

</details>
<!-- /snippet -->

### Feeding a long-running mesh

When input keeps arriving, run once and feed the mesh from a channel with the
[feed plugin](Ready-made-plugins#feed-signals-from-a-channel) instead of looping over `Run`. The
mesh never waits for the channel, so a mesh that must outlive quiet spells needs something that
keeps it busy: here a component that loops a signal back to itself. A read timeout keeps that
loop from spinning while the channel is empty.

<!-- snippet: patterns/long-running#server output -->
```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

ch := make(chan feed.Message, 64)
fm, err := fmesh.New("server",
    feed.WithChannel(ch, feed.WithBatch(0), feed.WithReadTimeout(10*time.Millisecond)),
    fmesh.WithUnlimitedTime(),
    fmesh.WithUnlimitedCycles(),
)
if err != nil {
    log.Fatal(err)
}

// keepalive loops a signal back to itself, so the mesh outlives quiet spells.
keepalive, err := component.New("keepalive",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return this.OutputByName("out").PutPayloads(true)
    }),
)
if err != nil {
    log.Fatal(err)
}
parser, err := component.New("parser",
    component.WithInputs("raw"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        for p := range this.InputByName("raw").Signals().Payloads() {
            if p == "quit" {
                cancel() // stop the mesh from inside
                return nil
            }
            fmt.Println("event:", p)
        }
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(keepalive, parser); err != nil {
    log.Fatal(err)
}
_ = keepalive.LoopbackPipe("out", "in")
_ = keepalive.InputByName("in").PutPayloads(true)

go func() { // any producer: a socket, a queue, a ticker
    for _, ev := range []string{"login", "click", "quit"} {
        select {
        case ch <- feed.PutPayloads("parser", "raw", ev):
        case <-ctx.Done(): // Run returned: nothing reads the channel any more
            return
        }
    }
}()

_, err = fm.Run(ctx)
if errors.Is(err, fmesh.ErrRunCanceled) {
    err = nil // canceled on purpose: a clean stop
}
fmt.Println("stopped, error:", err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/6p6GsYWMRJB) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/long-running/main.go)</sup>

<details>
<summary>Output</summary>

```text
event: login
event: click
stopped, error: <nil>
```

</details>
<!-- /snippet -->

- **Who stops whom.** `keepalive` never runs out of work, so this mesh runs until its context is
  canceled: here by the parser, or by the caller. Messages still on the channel then are not
  delivered. `Run` returning wakes a sender stuck on a full buffer through `ctx.Done()`.
- **Trade-offs of a keepalive.** It activates every cycle, so the mesh is never seen as
  livelocked: a real stall elsewhere runs until canceled. And every cycle that finds the channel
  empty waits for the read timeout.
- **Results.** `RuntimeInfo` comes back only when `Run` returns. Observe a long-running mesh from
  `AfterCycle` hooks (see [Streaming to the outside world](#streaming-to-the-outside-world)).
- **One run.** A second `Run` meanwhile returns `ErrAlreadyRunning`.

### Interactive stepping

You can step a mesh from a REPL, a UI or a network endpoint. **One goroutine owns the mesh**: only
it puts signals, runs and reads, because the mesh is not safe for concurrent use from outside.
Other goroutines send it work over a channel of closures. The [run report](Inspecting-a-run)
tells an idle step apart:

<!-- snippet: patterns/interactive#owner output -->
```go
commands := make(chan func(fm *fmesh.FMesh))

go func() { // any other goroutine sends work, never touches the mesh
    commands <- func(fm *fmesh.FMesh) {
        _ = fm.ComponentByName("echo").InputByName("in").PutPayloads("hello")
    }
    commands <- func(fm *fmesh.FMesh) {} // a command that puts nothing
    close(commands)
}()

// The owner: the only goroutine that puts signals, runs and reads.
for cmd := range commands {
    cmd(fm)
    ri, err := fm.Run(ctx) // advance one step
    if err != nil {
        log.Fatal(err)
    }
    if ri.Cycles.Count(func(c *cycle.Cycle) bool { return c.HasActivatedComponents() }) == 0 {
        fmt.Println("idle step: wait for the next command")
    }
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/lJGPToVksqd) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/interactive/main.go)</sup>

<details>
<summary>Output</summary>

```text
echo: hello
idle step: wait for the next command
```

</details>
<!-- /snippet -->

To step one cycle at a time instead of one run, use the [debugger](Tools#debugger).

## Structuring a large mesh

### Component factories

Give each component a constructor returning `(*component.Component, error)`, and wrap errors at
each step. `main` then assembles the mesh from factories and holds no wiring detail. For families
of similar components, parameterize the factory (`newWorker(i int)`) and add them in bulk:
`fm.AddComponents(workers...)`.

> [!TIP]
> Add in bulk at scale. Each `AddComponents` call rebuilds the mesh's name-sorted component list,
> so adding n components one call at a time is O(n²): about 0.6 s for 10⁴ components and about a
> minute for 10⁵, against 0.06 s for 10⁵ in one call.

### Subsystem structs

Group related components in a plain Go struct with two methods: `AllComponents()` returns them
for `fm.AddComponents(node.AllComponents()...)`, and `ConnectTo(bus)` does the internal and
external wiring. `main` stays short.

### Nested mesh as a component

A whole mesh can hide behind one component that runs it: see
[Nested meshes](Components#nested-meshes). Split the wrapper's activation into phases with
`component.Sequential`: `component.RequireInputs` validates, `port.MultiForward` forwards inputs
in, `inner.Run(ctx)` acts, and `port.MultiForward` forwards the results out. Build the inner mesh
**once**, in the wrapper's factory, so its state persists across ticks.

### Convention-based wiring

With many components, explicit pipe lists get long. Pick a port-naming convention and wire by
lookup, keeping port names as constants in one package. Collect the edges into a `[]port.Pipe` and
pass them to `port.MultiPipe(edges...)`: a name that does not match is reported by name instead of
panicking later. The [autowire plugin](Ready-made-plugins#autowire-pipes-by-naming-convention)
does this for you, as components are added.

### Table-driven activation functions

When components differ only in data, build the activation function from a table:

<!-- snippet: patterns/table#table -->
```go
type handler func(this *component.Component, sig *signal.Signal) error

func activationFromTable(handlers map[string]handler) component.ActivationFunc {
    return func(ctx context.Context, this *component.Component) error {
        for sig := range this.InputByName("in").Signals().All() {
            h, ok := handlers[sig.Meta().ValueOrDefault("cmd", "")]
            if !ok {
                continue // ignore unknown commands
            }
            if err := h(this, sig); err != nil {
                return err
            }
        }
        return nil
    }
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/UhIjkp1onYX) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/table/main.go)</sup>
<!-- /snippet -->

<!-- snippet: patterns/table#body output -->
```go
c, err := component.New("account",
    component.WithInputs("in"),
    component.WithInitialState(func(s component.State) { s.Set("balance", 0) }),
    component.WithActivationFunc(activationFromTable(map[string]handler{
        "deposit": func(this *component.Component, sig *signal.Signal) error {
            this.State().Upsert("balance", func(old any) any { return old.(int) + sig.PayloadOrDefault(0) })
            return nil
        },
        "withdraw": func(this *component.Component, sig *signal.Signal) error {
            this.State().Upsert("balance", func(old any) any { return old.(int) - sig.PayloadOrDefault(0) })
            return nil
        },
    })),
)
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("in").PutSignals(
    signal.New(100).WithMeta("cmd", "deposit"),
    signal.New(30).WithMeta("cmd", "withdraw"),
    signal.New(5).WithMeta("cmd", "audit"), // unknown: ignored
)
c.MaybeActivate(context.Background())
fmt.Println("balance:", c.State().Get("balance"))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/UhIjkp1onYX) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/table/main.go)</sup>

<details>
<summary>Output</summary>

```text
balance: 70
```

</details>
<!-- /snippet -->

A table splits an activation by **data**. To split it by **phase** (guard, compute, publish), use
the combinators: [Composing activation functions](Components#composing-activation-functions).

## Metadata techniques

API: [Metadata](Metadata).

- **Route by metadata**: filters check `sig.Meta().ValueIs(k, v)`, as the router above does.
- **Find components by role**: `fm.Components().Find(...)` over entries like `role=aggregator`
  keeps orchestration code free of names, as the pipeline above does.
- **Numeric fields as metadata** when the mesh needs to look at them, like the tick above. Use a
  struct payload when it does not.
- **Tag the source when merging**, so one collector port can carry signals from many sources, and
  **tag a whole group** at once:

<!-- snippet: patterns/tag-source#tag -->
```go
err = port.ForwardWithMap(ctx, src, collector.InputByName("in"), func(s *signal.Signal) *signal.Signal {
    return s.WithMeta("from", name)
})
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/TM4Gzo2zOh6) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/tag-source/main.go)</sup>
<!-- /snippet -->

<!-- snippet: patterns/tag-source#group output -->
```go
batch := signal.NewGroup("a", "b").WithMetaOnEach("to", "usb")
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/TM4Gzo2zOh6) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/tag-source/main.go)</sup>

<details>
<summary>Output</summary>

```text
21.5 from kitchen
22 from kitchen
2 usb
```

</details>
<!-- /snippet -->

## Observing a running mesh

### Streaming to the outside world

External consumers (TUIs, dashboards) should never touch the mesh. Publish from a hook to a sink:
`AfterRun` when each `Run` is one step, `AfterCycle` for a long-running mesh (it runs before the
drain, so the cycle's outputs are still on the output ports).

<!-- snippet: patterns/streaming#sink -->
```go
// Sink is anything that takes lines: stdout, a socket, a no-op in tests.
type Sink interface{ Publish(line string) error }

type stdout struct{}

func (stdout) Publish(line string) error { fmt.Println("published:", line); return nil }
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/lGVracuNdlS) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/streaming/main.go)</sup>
<!-- /snippet -->

<!-- snippet: patterns/streaming#hook output -->
```go
fm, err := fmesh.New("dashboard", fmesh.WithHooks(func(h *fmesh.Hooks) {
    h.AfterRun(func(ctx context.Context, mesh *fmesh.FMesh) error {
        for line := range mesh.ComponentByName("publisher").OutputByName("stream").Signals().All() {
            if err := sink.Publish(line.PayloadOrDefault("")); err != nil {
                return err
            }
        }
        return nil
    })
}))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/lGVracuNdlS) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/streaming/main.go)</sup>

<details>
<summary>Output</summary>

```text
published: cpu 12%
published: mem 40%
```

</details>
<!-- /snippet -->

Make a real sink **non-blocking and lossy** (a buffered channel, drop and count on overflow), so
a slow observer never slows the mesh. To watch many components, add one *aggregator* component
that receives every observable port and re-emits on one output.

### Error side-channels

Give fallible components an `errors` output port, piped to a collector. On a per-item failure,
emit to that port and continue. Returning an error stops the whole mesh under the default
strategy, so keep it for truly fatal conditions.

<!-- snippet: patterns/error-channel#parser output -->
```go
parser, err := component.New("parser",
    component.WithInputs("in"),
    component.WithOutputs("out", "errors"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        for p := range this.InputByName("in").Signals().Payloads() {
            n, err := strconv.Atoi(p.(string))
            if err != nil { // a bad item, not a fatal error: report it and go on
                if err := this.OutputByName("errors").PutPayloads(err.Error()); err != nil {
                    return err
                }
                continue
            }
            if err := this.OutputByName("out").PutPayloads(n); err != nil {
                return err
            }
        }
        return nil
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/4D-s6a9gYr_y) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/patterns/error-channel/main.go)</sup>

<details>
<summary>Output</summary>

```text
problem: strconv.Atoi: parsing "two": invalid syntax
parsed: [1 3]
```

</details>
<!-- /snippet -->

## Field-tested gotchas

- **A component activates when *any* input has signals.** If a phase must run once per tick, gate
  it on one port: `if !this.InputByName("time").HasSignals() { return nil }`.
- **`return nil` vs waiting.** `return nil` on partial input consumes what arrived;
  `component.ErrWaitKeepingInputs` keeps it until the rest arrives. See
  [Waiting for inputs](Components#waiting-for-inputs).
- **Read payloads with `As[T]()`** at trust boundaries, and treat a wrong type as a data error
  (an error port), not a panic. Or let [typecheck](Ready-made-plugins#typecheck-one-payload-type-per-port)
  refuse it at the port.
- **Signals are shared pointers.** Treat payloads as read-only:
  [Caveats](Caveats#payloads-are-shared-between-destinations).
- **Outputs are cleared at the start of each `Run`; inputs persist.** Read outputs after a run.
  Seed through input ports or state, never by filling outputs.
