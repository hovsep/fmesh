The error from `Run(ctx)` says *why* the mesh stopped. The **run report** says *what happened*: how
many cycles ran, which components activated in each, and how each activation ended. For most
programs, checking the error and reading the output ports is enough; the report is for debugging,
tests, tools and dashboards.

## RuntimeInfo

`Run(ctx)` returns `(*fmesh.RuntimeInfo, error)`. The report is filled in even when `Run` returns an
error (it is nil only with `ErrAlreadyRunning`).

| Field / method | Description |
|----------------|-------------|
| `Cycles *cycle.Group` | The ordered history of cycles |
| `StartedAt`, `StoppedAt` | Wall-clock timestamps |
| `Duration()` | Total run time |

Here `validate` fails in the first cycle, and the mesh runs on under `IgnoreAll`:

<!-- snippet: inspecting/report#body output -->
```go
fm := newMesh()
_ = fm.ComponentByName("parse").InputByName("in").PutPayloads("a")
_ = fm.ComponentByName("validate").InputByName("in").PutPayloads("")

ri, err := fm.Run(context.Background())
if err != nil {
    log.Printf("mesh stopped: %v (after %v)", err, ri.Duration())
}
if last := ri.Cycles.Last(); last != nil {
    fmt.Printf("ran %d cycles\n", last.Number()) // not Cycles.Len(): the history may hold fewer
}

for cyc := range ri.Cycles.All() {
    fmt.Printf("cycle #%d: %d activation(s), errors=%v\n",
        cyc.Number(), cyc.ActivationResults().Len(), cyc.HasActivationErrors())
}

first := ri.Cycles.ByNumber(1)
for r := range first.ActivationResults().All() { // component-name order
    fmt.Println(r.ComponentName(), r.Code(), r.IsError())
}
if r := first.ActivationResults().ByName("validate"); r.IsError() {
    fmt.Println("validate failed:", r.Err())
}
fmt.Println(first.AllErrorsCombined())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/cse9diDCX95) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/inspecting/report/main.go)</sup>

<details>
<summary>Output</summary>

```text
ran 3 cycles
cycle #1: 2 activation(s), errors=true
cycle #2: 1 activation(s), errors=false
cycle #3: 0 activation(s), errors=false
parse Success false
validate Failed true
validate failed: component returned an error: empty record
component validate has activation error: component returned an error: empty record
```

</details>
<!-- /snippet -->

What the history holds:

- **`WithCyclesHistoryLimit(n)`** (default 1000) keeps only the `n` most recent cycles. The default
  equals the default cycles limit, so a run on the default config keeps all of its cycles; a run
  with `WithUnlimitedCycles()` keeps the last 1000. `WithUnlimitedCyclesHistory()` keeps every
  cycle. See [Bounding memory on long runs](Configuration#bounding-memory-on-long-runs).
- **Idle components are not recorded.** A cycle holds results only for components that activated in
  it. If `ByName(name)` returns `nil`, the component did not activate.
- **The last cycle** of a natural stop is the one in which nothing activated.

## Reading a cycle

Each entry of `RuntimeInfo.Cycles` is a `*cycle.Cycle`:

| Method | Description |
|--------|-------------|
| `Number()` | Sequence number, from 1 |
| `ActivationResults()` | Per-component results for this cycle |
| `HasActivationErrors()` / `HasActivationPanics()` | Any errors / panics |
| `HasActivatedComponents()` | At least one component activated |
| `AllActivatedAreWaiting()` | Every component that activated is waiting for inputs |
| `AllErrorsCombined()` / `AllPanicsCombined()` | All errors joined, in component-name order |
| `Meta()` | The cycle's own metadata store |

`RuntimeInfo.Cycles` has the usual [group API](Collections-and-groups#groups) (`All`, `First`,
`Last`, `Find`, `Filter`, `Count`, ...) and `ByNumber(n)`, which finds a cycle by its number even
after the history limit dropped older ones.

## Activation results

Each activation produces a `*component.ActivationResult`:

| Method | Returns |
|--------|---------|
| `ComponentName()` | The component |
| `Activated()` | Whether it activated (false only for `ActivationCodeNoInput`) |
| `Code()` | How it ended: see [Activation result codes](Error-handling#activation-result-codes) |
| `Err()` | All errors joined |
| `Errors()` | The list: the function's error plus any hook errors, or one per attempt with `WithRetry` |
| `IsError()`, `IsPanic()`, `IsWaiting()`, `KeepsInputs()` | The outcome, by kind |

The per-cycle collection has `ByName`, `All` (component-name order), `Filter`, `Find`, `Any`,
`Every` and `Count`:

<!-- snippet: inspecting/report#results -->
```go
first := ri.Cycles.ByNumber(1)
for r := range first.ActivationResults().All() { // component-name order
    fmt.Println(r.ComponentName(), r.Code(), r.IsError())
}
if r := first.ActivationResults().ByName("validate"); r.IsError() {
    fmt.Println("validate failed:", r.Err())
}
fmt.Println(first.AllErrorsCombined())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/cse9diDCX95) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/inspecting/report/main.go)</sup>
<!-- /snippet -->

## Watching a run as it happens

The report comes back only when `Run` returns. To see each cycle as it ends (for a long-running
mesh, a live view, or to keep less history), read it in an `AfterCycle` hook: `cc.Cycle` is the
cycle that just ran, with its results. See [Mesh hooks](Hooks#mesh-hooks), the
[profiler](Ready-made-plugins#profiler-time-every-component) for timings, and the
[debugger](Tools#debugger) to step through a run in the browser.

## Walking the structure

`fm.Walk(visitor)` visits the mesh, then each component followed by its input and output ports (all
by name), then every pipe. It is what the [exporters](Export#writing-your-own-exporter) are built on;
use it for any tool that needs the whole graph.
