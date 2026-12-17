F-Mesh has a handful of ideas. Once they click, every other page is detail.

## The parts

```mermaid
flowchart LR
    subgraph A["component A"]
        direction LR
        ai(("in")) --> af["activation<br/>function"] --> ao(("out"))
    end
    subgraph B["component B"]
        direction LR
        bi(("in")) --> bf["activation<br/>function"] --> bo(("out"))
    end
    ao == "pipe (signals)" ==> bi
```

| Concept | What it is | Page |
|---|---|---|
| **Mesh** (`*fmesh.FMesh`) | The graph and the engine that runs it. It owns the components. | [Running a mesh](Running-a-mesh) |
| **Component** (`*component.Component`) | A named unit of work: input ports, output ports and one **activation function**. | [Components](Components) |
| **Port** (`*port.Port`) | An input or output of one component. It buffers signals in arrival order. | [Ports](Ports) |
| **Pipe** | A connection from one output port to one input port. | [Pipes](Pipes) |
| **Signal** (`*signal.Signal`) | One piece of data: a payload of any type plus optional metadata. | [Signals](Signals) |
| **Metadata** (`*meta.Meta`) | String, bool and number tags on every entity, for routing and filtering. | [Metadata](Metadata) |
| **Cycle** (`*cycle.Cycle`) | One tick of a run: every ready component activates once. | [Inspecting a run](Inspecting-a-run) |

Components never call each other. A component reads signals from its own input ports and puts
signals on its own output ports; the pipes decide where they go. So a component knows nothing about
its neighbors, and the wiring is the program.

## A run is a series of cycles

`fm.Run(ctx)` repeats one cycle after another until the mesh stops:

```mermaid
flowchart TD
    start(["Run(ctx)"]) --> cycle["new cycle: activate every component<br/>with input signals, concurrently, once each"]
    cycle --> idle{"nothing<br/>activated?"}
    idle -- yes --> done(["natural stop: Run returns nil"])
    idle -- no --> stop{"error, panic, limit,<br/>livelock or cancel?"}
    stop -- yes --> fail(["Run returns the error"])
    stop -- no --> drain["drain: clear the inputs that were read,<br/>move outputs through pipes"]
    drain --> cycle
```

1. **Activate.** Every component with at least one signal on any input port activates. They run
   concurrently, on up to `GOMAXPROCS` goroutines, and each one at most once per cycle.
2. **Check.** The mesh decides whether to stop: an error under the error strategy, a cycle or time
   limit, a canceled context, a livelock.
3. **Drain.** Inputs that were read are cleared, and every output signal moves through its pipes to
   the downstream input ports.

The run stops **naturally** after a cycle in which nothing activated. Here is a three-stage chain, with a hook
that prints which components activated in each cycle:

<!-- snippet: core-concepts/cycles#mesh output -->
```go
parse, enrich, store := stage("parse"), stage("enrich"), stage("store")

fm, err := fmesh.New("chain", fmesh.WithHooks(func(h *fmesh.Hooks) {
    // AfterCycle runs once per cycle, after its activations and before the drain.
    h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        var names []string
        for r := range cc.Cycle.ActivationResults().All() {
            names = append(names, r.ComponentName())
        }
        if len(names) == 0 {
            names = []string{"nothing activated, so the mesh stops"}
        }
        fmt.Printf("cycle %d: %s\n", cc.Cycle.Number(), strings.Join(names, ", "))
        return nil
    })
}))
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(parse, enrich, store); err != nil {
    log.Fatal(err)
}
if err := port.MultiPipe(
    port.Pipe{From: parse.OutputByName("out"), To: enrich.InputByName("in")},
    port.Pipe{From: enrich.OutputByName("out"), To: store.InputByName("in")},
); err != nil {
    log.Fatal(err)
}

if err := parse.InputByName("in").PutPayloads("order#1", "order#2"); err != nil {
    log.Fatal(err)
}
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}

for s := range store.OutputByName("out").Signals().All() {
    fmt.Println(s.Payload())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/u5nd7eP1iXA) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/core-concepts/cycles/main.go)</sup>

<details>
<summary>Output</summary>

```text
cycle 1: parse
cycle 2: enrich
cycle 3: store
cycle 4: nothing activated, so the mesh stops
order#1 → parse → enrich → store
order#2 → parse → enrich → store
```

</details>
<!-- /snippet -->

A signal moves one pipe per cycle. Within one cycle, components see only what the previous cycle
delivered, never each other's fresh output.

## What follows from it

- **No goroutines or channels in your code.** Concurrency comes from components being ready in the
  same cycle; synchronization comes from the cycle boundary.
- **Determinism.** Signals on a port keep their order, and every traversal (components, ports,
  pipes into one port) goes in name order. With deterministic activation functions, the same input
  gives the same output on every run. See [Ordering guarantees](Running-a-mesh#ordering-guarantees).
- **Activation functions return.** A component is not a long-running goroutine. It reads, computes,
  writes and returns. Something that never returns blocks the run.
- **The structure is frozen during a run.** Adding, removing or piping fails with
  `fmesh.ErrStructureLocked` while `Run` is in progress. Build first, then run.
- **A mesh can run again.** Component state, metadata, hooks and unread inputs survive a run;
  outputs are cleared when the next one starts.

## Copy-on-write and in place

One rule covers the whole API:

| Type | Style | Methods |
|---|---|---|
| `signal.Signal`, `signal.Group` | **copy-on-write**: a change returns a new value | `With*`, `Without*`, `Map*`, `Filter` |
| everything else (mesh, component, port, collections, cycles, metadata stores) | **mutates in place** | `Set*`, `Add*`, `Remove*`, `Meta().Set(...)` |

Signals are copy-on-write because fan-out hands the same signal to several components at once. The
payload itself is not copied: treat what you receive as read-only.

## Errors and nil

- A method that can fail returns `error` last. There is no chainable-error style.
- A lookup (`ComponentByName`, `InputByName`, `ByName`, `First`, `Find`) returns `nil` when it finds
  nothing. See [Port lookups return nil](Caveats#port-lookups-return-nil).
- Every hook and activation function takes a `context.Context` first. Construction and wiring
  (`New`, `AddComponents`, `PipeTo`, `PutSignals`) take none.

## Where things live

The core is only what it takes to run a mesh. Everything optional is a separate module in
[fmesh-hub](https://github.com/hovsep/fmesh-hub): the profiler, autowiring, cron schedules, feeding a
running mesh from a channel, persistent state, port type checks, exporters and tools. See
[Ready-made plugins](Ready-made-plugins), [Export](Export) and [Tools](Tools).
