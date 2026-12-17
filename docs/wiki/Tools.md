Tools in [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/tools) work *with* a mesh
rather than inside it. Each is its own Go module.

| Module | What it does |
|--------|--------------|
| [`tools/debugger`](#debugger) | Step through a mesh in the browser, with breakpoints |
| [`tools/expr2mesh`](#expr2mesh) | Turn an expression string into a mesh |

## debugger

Run a mesh one cycle at a time, stop on breakpoints, and look at the graph, the signals on every
port, component state and the last cycle's results in a web UI.

![The debugger paused on a breakpoint](https://raw.githubusercontent.com/hovsep/fmesh-hub/main/tools/debugger/docs/screenshot.png)

The UI drives the run through the same methods a program or a test can call. This program pauses
on a breakpoint and continues; set `DEBUGGER_ADDR=localhost:8080` to also serve the UI:

<!-- snippet: tools/debugger#debugger output -->
```go
d, err := debugger.New(fm, debugger.WithBreakpoints(debugger.OnComponent("store")))
if err != nil {
    log.Fatal(err)
}
if os.Getenv("DEBUGGER_ADDR") != "" { // e.g. localhost:8080, then open it in a browser
    go func() { log.Fatal(http.ListenAndServe(os.Getenv("DEBUGGER_ADDR"), d.Handler())) }()
}

ctx := context.Background()
done := make(chan error)
go func() {
    _, err := fm.Run(ctx) // pauses before cycle 1
    done <- err
}()

// The UI drives the run with the same calls.
for {
    mode, err := d.WaitPaused(ctx)
    if err != nil {
        log.Fatal(err)
    }
    if mode == debugger.Finished {
        break
    }
    s := d.Snapshot()
    fmt.Println("paused before cycle", s.Cycle, "hit:", s.Hit)
    d.Continue() // or d.Step()
}
fmt.Println("run error:", <-done)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/JdP6EUXl1FW) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/tools/debugger/main.go)</sup>

<details>
<summary>Output</summary>

```text
paused before cycle 1 hit: []
paused before cycle 2 hit: [store]
run error: <nil>
```

</details>
<!-- /snippet -->

- The debugger pauses **only between cycles**, in a `BeforeCycle` hook, so every snapshot is
  consistent. A breakpoint stops *before* the activation, with its inputs visible.
- `OnComponent(name)` hits before a cycle in which the component activates; `OnPort(component,
  port)` before a cycle in which that input holds signals.
- `Step` runs one cycle, `Continue` to the next breakpoint, `Pause` stops. Every `Run` starts
  paused.
- Call `New` after installing other plugins: cycle hooks run in registration order.

> [!WARNING]
> Time spent paused counts against the time limit (5s by default). Build a mesh you debug with
> `fmesh.WithUnlimitedTime()`. The UI has no authentication: serve it on localhost only.

```bash
go get github.com/hovsep/fmesh-hub/tools/debugger
```

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/tools/debugger/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/tools/debugger).

## expr2mesh

`expr2mesh` turns an expression in the [expr](https://github.com/expr-lang/expr) language into a
mesh: every node of the syntax tree becomes a component, every edge a pipe, and the root's value
is the result.

<!-- snippet: tools/expr2mesh#body output -->
```go
ctx := context.Background()

e, err := expr2mesh.Build(`(a + b) * max(a, c) > 10 ? "high" : "low"`)
if err != nil {
    log.Fatal(err)
}
fmt.Println("inputs:", e.Inputs())
fmt.Println("depth:", e.Depth()) // cycles until the root has its value

for _, env := range []map[string]any{
    {"a": 1, "b": 2, "c": 9},
    {"a": 1, "b": 1, "c": 1},
} {
    v, err := e.Eval(ctx, env)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(env, "=>", v)
}

// The mesh is a plain *fmesh.FMesh: export it, profile it, step through it.
fmt.Println("components:", e.Mesh().Components().Len())

// A failure inside a component travels on as a value and names the subexpression.
div, err := expr2mesh.Build(`a % b`)
if err != nil {
    log.Fatal(err)
}
_, err = div.Eval(ctx, map[string]any{"a": 1, "b": 0})
fmt.Println(strings.SplitN(err.Error(), "\n", 2)[0])
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/xuo1JQtNEDi) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/tools/expr2mesh/main.go)</sup>

<details>
<summary>Output</summary>

```text
inputs: [a b c]
depth: 5
map[a:1 b:2 c:9] => high
map[a:1 b:1 c:1] => low
components: 12
a % b: runtime error: integer divide by zero (1:4)
```

</details>
<!-- /snippet -->

- Variables fan out to every use; operators, builtins and fields are components with inputs
  `arg0..argN`; the root is piped to a `result` component.
- Branches are eager: both sides of a ternary, `&&`, `||` and `??` are computed.
- Errors are values: a failure travels on and `Eval` returns it with the subexpression that
  failed.
- `WithFuncs` adds Go functions; `WithMeshOptions` passes options (plugins, limits) to `fmesh.New`.

Use it to see a formula as a graph (export `e.Mesh()`, see [Export](Export)), to watch
intermediate values as signals, or as a ready-made non-trivial mesh for tests and benchmarks.

```bash
go get github.com/hovsep/fmesh-hub/tools/expr2mesh
```

More: [README](https://github.com/hovsep/fmesh-hub/blob/main/tools/expr2mesh/README.md),
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/tools/expr2mesh).
