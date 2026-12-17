Export a mesh as data or as a diagram: its structure, or its state after any cycle of a run.

| Format | Package | Module |
|--------|---------|--------|
| JSON | [`json`](https://github.com/hovsep/fmesh-hub/tree/main/export/json) | [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/export) |
| YAML | [`yaml`](https://github.com/hovsep/fmesh-hub/tree/main/export/yaml) | [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/export) |
| [Graphviz DOT](https://graphviz.org) | [`dot`](https://github.com/hovsep/fmesh-hub/tree/main/export/dot) | [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/export) |
| [Mermaid](https://mermaid.js.org) | [`mermaid`](https://github.com/hovsep/fmesh-hub/tree/main/export/mermaid) | [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/export) |
| [D2](https://d2lang.com) | [`d2`](https://github.com/hovsep/fmesh-hub/tree/main/export/d2) | [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/export) |
| [PlantUML](https://plantuml.com) | [`plantuml`](https://github.com/hovsep/fmesh-hub/tree/main/export/plantuml) | [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/export) |
| Walkable 3D scene ([Three.js](https://threejs.org)) | [`three`](https://github.com/hovsep/fmesh-hub/tree/main/export/three) | [fmesh-hub](https://github.com/hovsep/fmesh-hub/tree/main/export) |

Every format implements the `export.Exporter` interface from the root of the hub's `export` module
(`import "github.com/hovsep/fmesh-hub/export"`), so you can swap one for another.

```bash
go get github.com/hovsep/fmesh-hub/export/mermaid  # or /json, /yaml, /dot, /d2, /plantuml, /three
```

## One interface

Every exporter implements `export.Exporter`, from the root package of the `export` module
(`import "github.com/hovsep/fmesh-hub/export"`):

| Method | Exports |
|--------|---------|
| `Export(fm *fmesh.FMesh) ([]byte, error)` | the structure |
| `ExportCycle(fm *fmesh.FMesh, c *cycle.Cycle) ([]byte, error)` | the structure plus one cycle's results |

- Create an exporter once with its options, for example `mermaid.New()` or `json.New()`, and
  reuse it. It keeps no state besides its options.
- Exporting only reads the mesh. It never changes it.
- The output is deterministic: equal meshes give the same bytes.
- Exporters are not plugins. Nothing is attached to the mesh.
- A nil mesh returns `export.ErrNilMesh`, and `ExportCycle` with a nil cycle returns
  `export.ErrNilCycle`.

## The structure

<!-- snippet: export/mermaid#export mermaid -->
```go
src, err := mermaid.New().Export(fm) // the mesh does not need to run first
if err != nil {
    log.Fatal(err)
}
fmt.Print(string(src)) // or os.WriteFile("mesh.mmd", src, 0o644)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/sMv-JlK8ktP) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/export/mermaid/main.go)</sup>

The program prints this diagram:

```mermaid
---
title: "orders"
---
flowchart LR
  subgraph s1["check"]
    c2["forwards what it gets"]
    p3(("in"))
    p3 --> c2
    p4(("out"))
    c2 --> p4
  end
  subgraph s5["parse"]
    c6["forwards what it gets"]
    p7(("in"))
    p7 --> c6
    p8(("out"))
    c6 --> p8
  end
  subgraph s9["store"]
    c10["forwards what it gets"]
    p11(("in"))
    p11 --> c10
    p12(("out"))
    c10 --> p12
  end
  p4 ==> p11
  p8 ==> p3
```
<!-- /snippet -->

The mesh does not need to run first. The JSON and YAML exporters also include metadata.

## Each cycle

`ExportCycle` draws the mesh as it was in one cycle: each component is colored by how its
activation ended, and failed components show their error. A component with no result had no
input.

**After a run:** `RuntimeInfo.Cycles` holds the retained cycles: all of them on the default config,
the last 1000 by default on a longer run (`fmesh.WithUnlimitedCyclesHistory` keeps all).

<!-- snippet: export/cycles#after output -->
```go
ri, err := fm.Run(context.Background())
if err != nil {
    log.Fatal(err)
}
for c := range ri.Cycles.All() {
    frame, err := e.ExportCycle(fm, c) // each component colored by its result
    if err != nil {
        log.Fatal(err)
    }
    name := fmt.Sprintf("cycle-%03d.mmd", c.Number())
    fmt.Println(name, len(frame) > 0) // or os.WriteFile(name, frame, 0o644)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/wTTu4Kh3gPk) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/export/cycles/main.go)</sup>

<details>
<summary>Output</summary>

```text
cycle-001.mmd true
cycle-002.mmd true
cycle-003.mmd true
live cycle 1 true
live cycle 2 true
live cycle 3 true
```

</details>
<!-- /snippet -->

**During a run:** export each cycle as it ends, in an `AfterCycle` hook. Use this for long runs,
or with `fmesh.WithCyclesHistoryLimit`, which keeps only the latest cycles.

<!-- snippet: export/cycles#during -->
```go
// Or export each cycle as it ends, for long runs or a short history:
err = fm.SetupHooks(func(h *fmesh.Hooks) {
    h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        frame, err := e.ExportCycle(cc.FMesh, cc.Cycle)
        if err != nil {
            return err
        }
        fmt.Println("live cycle", cc.Cycle.Number(), len(frame) > 0)
        return nil
    })
})
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/wTTu4Kh3gPk) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/export/cycles/main.go)</sup>
<!-- /snippet -->

> [!TIP]
> Mermaid renders on GitHub, GitLab and in this wiki: paste the output into a ` ```mermaid ` block,
> as above, and the diagram lives in your README with no extra tools.

Default colors: green = OK, yellow/gold = no input, red = error, pink = panic,
blue / purple = waiting (dropping / keeping inputs). The DOT graph also has a legend with the count
of components in each state. The JSON and YAML exporters list each component's result code and errors.

## Pick a format at run time

The shared interface makes this a map, for example for a CLI flag:

<!-- snippet: export/formats#pick -->
```go
exporters := map[string]export.Exporter{
    "yaml":    yaml.New(),
    "mermaid": mermaid.New(),
    "dot":     dot.New(),
}
e, ok := exporters[format]
if !ok {
    log.Fatalf("unknown format %q", format)
}
data, err := e.Export(fm)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/u6smAitPQYV) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/export/formats/main.go)</sup>
<!-- /snippet -->

## Options

Options go to `New`. Each one sets one thing on top of the defaults; anything you do not set keeps
its default.

| Package | Options |
|---------|---------|
| `dot` | `WithAttrs(element, attrs)`, `WithResultAttrs(code, attrs)`, `WithComponentLabel(label)` |
| `mermaid` | `WithDirection("TB")` (`LR` default), `WithResultColor(code, color)` |
| `d2` | `WithDirection("down")` (`right` default), `WithResultColor(code, color)` |
| `plantuml` | `WithDirection("top to bottom")` (`"left to right"` default), `WithResultColor(code, color)` |
| `three` | `WithSpacing(40)` (`28` default, at least `16`), `WithResultColor(code, color)` |
| `json`, `yaml` | none |

An invalid option, such as an unknown direction, makes `Export` and `ExportCycle` return an error.
Each package README lists the details.

## Rendering

| Format | Command line | Online |
|--------|--------------|--------|
| DOT | `dot -Tsvg mesh.dot -o mesh.svg` ([Graphviz](https://graphviz.org)) | [edotor.net](https://edotor.net) |
| Mermaid | `mmdc -i mesh.mmd -o mesh.svg` ([mermaid-cli](https://github.com/mermaid-js/mermaid-cli)) | [mermaid.live](https://mermaid.live) |
| D2 | `d2 mesh.d2 mesh.svg` ([D2 CLI](https://d2lang.com/tour/install)) | [play.d2lang.com](https://play.d2lang.com) |
| PlantUML | `plantuml -tsvg mesh.puml` (needs Java) | [plantuml.com/plantuml](https://www.plantuml.com/plantuml) |
| 3D scene | none: open `mesh.html` in a browser (it loads Three.js from a CDN) | |

- **PlantUML** files also render in many IDEs and wikis with a PlantUML plugin.
- **Animation** of a per-cycle export: render each cycle to PNG, then join them, for example with
  ImageMagick: `convert -delay 100 -loop 0 cycle-*.png mesh.gif`.

## Live examples

After a merge, the fmesh-hub CI renders one showcase mesh (fan-out, fan-in, an error and a
wait) in each diagram format the merge touched. These are the latest pictures. The
[export README](https://github.com/hovsep/fmesh-hub/tree/main/export#live-examples) also has the animated
per-cycle replays.

| DOT | Mermaid |
|-----|---------|
| <img src="https://raw.githubusercontent.com/hovsep/fmesh-hub/ci-graphs-export/latest/dot/static.png" width="360" alt="DOT structure"> | <img src="https://raw.githubusercontent.com/hovsep/fmesh-hub/ci-graphs-export/latest/mermaid/static.png" width="360" alt="Mermaid structure"> |
| **D2** | **PlantUML** |
| <img src="https://raw.githubusercontent.com/hovsep/fmesh-hub/ci-graphs-export/latest/d2/static.png" width="360" alt="D2 structure"> | <img src="https://raw.githubusercontent.com/hovsep/fmesh-hub/ci-graphs-export/latest/plantuml/static.png" width="360" alt="PlantUML structure"> |

## Tip: an export flag

The mesh is fully built before it runs. So you can put export behind an env variable or CLI flag:
build the mesh, write the diagram, and exit without running.

<!-- snippet: export/flag#flag -->
```go
if os.Getenv("MESH_GRAPH") == "1" { // write the diagram and exit without running
    src, err := mermaid.New().Export(fm)
    if err != nil {
        log.Fatal(err)
    }
    if err := os.WriteFile(fm.Name()+".mmd", src, 0o644); err != nil {
        log.Fatal(err)
    }
    return
}
_, err = fm.Run(context.Background())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/Qi-0Zp18YeH) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/export/flag/main.go)</sup>
<!-- /snippet -->

## Writing your own exporter

Implement `fmesh.Visitor` and call `fm.Walk`. `Walk` visits the mesh, then each component followed
by its input and output ports (all by name), then every pipe. Every port is visited before any pipe
that touches it, so an exporter can draw nodes first and edges after.

<!-- snippet: export/visitor#visitor -->
```go
type counter struct{ components, ports, pipes int }

func (c *counter) VisitMesh(*fmesh.FMesh) error                     { return nil }
func (c *counter) VisitComponent(*component.Component) error        { c.components++; return nil }
func (c *counter) VisitPort(*component.Component, *port.Port) error { c.ports++; return nil }
func (c *counter) VisitPipe(from, to *port.Port) error              { c.pipes++; return nil }
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/74rwYJQvHN9) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/export/visitor/main.go)</sup>
<!-- /snippet -->

<!-- snippet: export/visitor#walk output -->
```go
var stats counter
if err := fm.Walk(&stats); err != nil {
    log.Fatal(err)
}
fmt.Printf("%+v\n", stats)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/74rwYJQvHN9) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/export/visitor/main.go)</sup>

<details>
<summary>Output</summary>

```text
{components:2 ports:2 pipes:1}
```

</details>
<!-- /snippet -->

Wrap it in a type with `Export` and `ExportCycle`, and add `var _ export.Exporter = (*MyExporter)(nil)`
so the compiler checks the shape. For a new diagram format, see
[Writing a new exporter](https://github.com/hovsep/fmesh-hub/tree/main/export#writing-a-new-exporter) in the
export README.
