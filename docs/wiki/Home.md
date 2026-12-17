F-Mesh (also FMesh or fmesh) is a Go framework for [Flow-Based Programming](https://en.wikipedia.org/wiki/Flow-based_programming).
You build a program as a graph: **components** do the work, **pipes** connect their **ports**, and
**signals** carry the data. The mesh runs in discrete, deterministic **cycles**, and the components
that are ready in a cycle run concurrently, without a goroutine or channel in your code.

```mermaid
flowchart LR
    src[source] --> min & max & sum
    min & max & sum --> report
```

That graph is the whole program in the [Getting started](Getting-started) guide: three
calculations run in parallel and a reporter waits for all three, with no `sync.WaitGroup` in
sight.

> [!TIP]
> Every Go snippet in this wiki is a program that CI builds and runs on every change. Click
> **▶ Run in the Go Playground** under any snippet to run the whole program in your browser.

## Install

```bash
go get github.com/hovsep/fmesh
```

F-Mesh needs Go 1.27 or later. The library imports nothing outside the standard library.

## Where to go

| If you want to... | Read |
|---|---|
| Build and run a first mesh in five minutes | [Getting started](Getting-started) |
| Understand how a run works | [Core concepts](Core-concepts), then [Running a mesh](Running-a-mesh) |
| Look up an entity | [Signals](Signals), [Metadata](Metadata), [Collections and groups](Collections-and-groups), [Components](Components), [Ports](Ports), [Pipes](Pipes) |
| Tune limits, concurrency or logging | [Configuration](Configuration) |
| Handle errors, panics and retries | [Error handling](Error-handling) |
| Read what happened in a run | [Inspecting a run](Inspecting-a-run) |
| Add behavior around your logic | [Hooks](Hooks), [Plugins](Plugins) |
| Use a ready-made plugin: profiler, autowire, cron, feed, statestore, typecheck | [Ready-made plugins](Ready-made-plugins) |
| Draw a mesh as Mermaid, DOT, D2, PlantUML, JSON, YAML or 3D | [Export](Export) |
| Step through a mesh in the browser, or turn a formula into a mesh | [Tools](Tools) |
| Structure a real mesh | [Patterns and recipes](Patterns-and-recipes) |
| Test components and meshes | [Testing](Testing) |
| Avoid the known surprises | [Caveats](Caveats) |

## Packages

The core module, `github.com/hovsep/fmesh`:

| Package | Holds |
|---|---|
| [`fmesh`](https://pkg.go.dev/github.com/hovsep/fmesh) | the mesh, its options, hooks and plugins, `Run` |
| [`component`](https://pkg.go.dev/github.com/hovsep/fmesh/component) | components, activation functions and their combinators, state, retry |
| [`port`](https://pkg.go.dev/github.com/hovsep/fmesh/port) | ports, pipes, forwarding helpers |
| [`signal`](https://pkg.go.dev/github.com/hovsep/fmesh/signal) | signals, signal groups, predicates |
| [`meta`](https://pkg.go.dev/github.com/hovsep/fmesh/meta) | the metadata store every entity carries |
| [`cycle`](https://pkg.go.dev/github.com/hovsep/fmesh/cycle) | the cycles of a run, in the run report |

Extensions live in [fmesh-hub](https://github.com/hovsep/fmesh-hub), each in its own Go module with
its own version, so the core stays small:

| Module | What it does |
|---|---|
| [`plugins/profiler`](Ready-made-plugins#profiler-time-every-component) | times runs, cycles and every component |
| [`plugins/autowire`](Ready-made-plugins#autowire-pipes-by-naming-convention) | pipes components together by port name |
| [`plugins/cron`](Ready-made-plugins#cron-a-job-every-n-th-cycle) | runs a job every N-th cycle |
| [`plugins/feed`](Ready-made-plugins#feed-signals-from-a-channel) | delivers signals from a channel into a running mesh |
| [`plugins/statestore`](Ready-made-plugins#statestore-keep-state-in-a-store) | keeps component state in a store; [`statestore-files`](Ready-made-plugins#statestore-files-state-in-files) keeps it in files |
| [`plugins/typecheck`](Ready-made-plugins#typecheck-one-payload-type-per-port) | refuses payloads of the wrong type at the port |
| [`export`](Export) | Mermaid, DOT, D2, PlantUML, JSON, YAML and 3D exporters |
| [`tools/debugger`](Tools#debugger) | steps through a mesh in the browser, with breakpoints |
| [`tools/expr2mesh`](Tools#expr2mesh) | turns an expression string into a mesh |

## Versioning

F-Mesh uses semantic versioning. Until it is used in production, **a minor version may break the
API**; [CHANGELOG.md](https://github.com/hovsep/fmesh/blob/main/CHANGELOG.md) lists every break
with before and after code. Release tags are plain semver (`v1.19.0`). Each release is also named
after an Armenian place, in the [release](https://github.com/hovsep/fmesh/releases) title.

The wiki documents the `main` branch, which is what the next release ships. The Playground runs
snippets against the latest release.

## Examples

[fmesh-examples](https://github.com/hovsep/fmesh-examples) holds complete programs grouped by what
they teach:

<details>
<summary><b>Basics</b>: the smallest useful meshes</summary>

- [string_processing](https://github.com/hovsep/fmesh-examples/tree/main/basics/string_processing): two components and one pipe
- [filter](https://github.com/hovsep/fmesh-examples/tree/main/basics/filter): metadata-based content routing
- [pipeline](https://github.com/hovsep/fmesh-examples/tree/main/basics/pipeline): a multi-stage chain that reads stdin and files

</details>

<details>
<summary><b>Patterns</b>: how a mesh is wired and driven</summary>

- [fibonacci](https://github.com/hovsep/fmesh-examples/tree/main/patterns/fibonacci): a generator built on a loopback pipe
- [nesting](https://github.com/hovsep/fmesh-examples/tree/main/patterns/nesting): a mesh running inside a component
- [load_balancer](https://github.com/hovsep/fmesh-examples/tree/main/patterns/load_balancer): round-robin dispatch and collect with indexed ports and component state
- [async_input](https://github.com/hovsep/fmesh-examples/tree/main/patterns/async_input): a mesh driven from outside, signals injected on a ticker
- [sensor_feed](https://github.com/hovsep/fmesh-examples/tree/main/patterns/sensor_feed): readings delivered into a running mesh with the feed plugin
- [persistent_state](https://github.com/hovsep/fmesh-examples/tree/main/patterns/persistent_state): component state that survives a restart, with statestore-files
- [retry](https://github.com/hovsep/fmesh-examples/tree/main/patterns/retry): `WithRetry` and `WithRetryIf`, temporary errors retried with backoff
- [state_machine](https://github.com/hovsep/fmesh-examples/tree/main/patterns/state_machine): states as components, transitions as pipes
- [actor_model](https://github.com/hovsep/fmesh-examples/tree/main/patterns/actor_model): mailboxes, ask/reply and a supervisor that restarts a crashed actor
- [autodiff](https://github.com/hovsep/fmesh-examples/tree/main/patterns/autodiff): a neural network learning XOR, values forward and gradients back
- [tree_search](https://github.com/hovsep/fmesh-examples/tree/main/patterns/tree_search): one component per tree node, one level per cycle
- [hypergraph](https://github.com/hovsep/fmesh-examples/tree/main/patterns/hypergraph): many-to-many edges, a reaction firing only when every reactant is there
- [fpga](https://github.com/hovsep/fmesh-examples/tree/main/patterns/fpga): generic logic cells flashed at runtime from a Verilog-like file
- [unix_pipes](https://github.com/hovsep/fmesh-examples/tree/main/patterns/unix_pipes): unix commands as components, one log analysed three ways at once
- [dns](https://github.com/hovsep/fmesh-examples/tree/main/patterns/dns): a recursive resolver with a TTL cache, one hop per cycle
- [rule_engine](https://github.com/hovsep/fmesh-examples/tree/main/patterns/rule_engine): rules from a config file compiled into a mesh on every run
- [stress_grid](https://github.com/hovsep/fmesh-examples/tree/main/patterns/stress_grid): up to a million identical cells, to find where F-Mesh stops scaling

</details>

<details>
<summary><b>Simulations</b>: systems evolving over time</summary>

- [electric_circuit](https://github.com/hovsep/fmesh-examples/tree/main/simulation/electric_circuit): a stateful feedback loop that stops on its own
- [can_bus](https://github.com/hovsep/fmesh-examples/tree/main/simulation/can_bus): a broadcast bus; the advanced variant models the full CAN stack
- [combustion_engine](https://github.com/hovsep/fmesh-examples/tree/main/simulation/combustion_engine): a four-cylinder engine driven from the browser
- [elevator](https://github.com/hovsep/fmesh-examples/tree/main/simulation/elevator): two elevators down to the last button and brake
- [restaurant](https://github.com/hovsep/fmesh-examples/tree/main/simulation/restaurant): one day in a restaurant, one mesh run per minute
- [life](https://github.com/hovsep/fmesh-examples/tree/main/simulation/life): a large body simulation with nested meshes and a live TUI

</details>

<details>
<summary><b>Graphics and web</b></summary>

- [graphviz](https://github.com/hovsep/fmesh-examples/tree/main/graphics/graphviz): static and per-cycle graph export
- [ray_tracer](https://github.com/hovsep/fmesh-examples/tree/main/graphics/ray_tracer): a wavefront 3D ray tracer with parallel tile bands
- [validation](https://github.com/hovsep/fmesh-examples/tree/main/web/validation): a mesh compiled to WebAssembly, running in the browser

</details>
