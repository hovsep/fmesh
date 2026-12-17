Ports are the connection points of components. Components never talk to each other directly
(unlike actors). They only put signals on their own output ports and read signals from their own
input ports. A component does not know where its signals go, which keeps it self-contained and
reusable.

Full API: [port package](https://pkg.go.dev/github.com/hovsep/fmesh/port).

## Inputs and outputs

- **Input ports** receive signals for the component to process.
- **Output ports** hold what the component produced until the drain moves it through pipes.

Both are the same type, [`port.Port`](https://pkg.go.dev/github.com/hovsep/fmesh/port#Port). A port
has a `Direction()`: `DirectionIn`, `DirectionOut`, or `DirectionUndefined` (misconfigured).
`IsInput()` and `IsOutput()` check it. A pipe always goes from an output to an input: `PipeTo`
between two inputs or two outputs returns `port.ErrInvalidPipeDirection`.

## Creating ports

### By name

The common way: name the ports in the component options, or add them later.

<!-- snippet: ports/by-name#body output -->
```go
c, err := component.New("processor",
    component.WithInputs("data", "config"),
    component.WithOutputs("result", "logs"),
)
if err != nil {
    log.Fatal(err)
}

// Or after construction
if err := c.AddInputs("control"); err != nil {
    log.Fatal(err)
}
if err := c.AddOutputs("debug"); err != nil {
    log.Fatal(err)
}

for p := range c.Inputs().All() {
    fmt.Println("in ", p.Name(), p.IsInput())
}
for p := range c.Outputs().All() {
    fmt.Println("out", p.Name(), p.IsOutput())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/10QzXRuASoz) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/by-name/main.go)</sup>

<details>
<summary>Output</summary>

```text
in  config true
in  control true
in  data true
out debug true
out logs true
out result true
```

</details>
<!-- /snippet -->

### One port with options

`WithInput` / `WithOutput` create one port and pass [port options](#port-options) to it:
description, metadata, hooks, plugins. After construction, `AddInput` / `AddOutput` do the same:

<!-- snippet: ports/options#body output -->
```go
c, err := component.New("counter",
    component.WithInput("count",
        port.WithDescription("Items to count"),
        port.WithPlugins(PositiveOnly{}),
    ),
    component.WithOutputs("total"),
)
if err != nil {
    log.Fatal(err)
}
if err := c.AddOutput("debug", port.WithMeta("level", "trace")); err != nil {
    log.Fatal(err)
}

in := c.InputByName("count")
fmt.Println(in.Description(), in.HasPlugin("positive-only"))
fmt.Println(c.OutputByName("debug").Meta().ValueOrDefault("level", ""))

fmt.Println(in.PutPayloads(3, 4))
fmt.Println(in.PutPayloads(5, -1)) // the whole batch is refused
fmt.Println(in.Signals().Len())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/S3Y8O_6N1oH) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/options/main.go)</sup>

<details>
<summary>Output</summary>

```text
Items to count true
trace
<nil>
onSignalsAdded hook failed: port count wants a positive int, got -1
2
```

</details>
<!-- /snippet -->

The port plugin used here rolls back a batch that has a bad signal, so a rejected batch never
reaches the component:

<!-- snippet: ports/options#decl -->
```go
// PositiveOnly is a port plugin: it refuses anything but positive ints.
type PositiveOnly struct{}

func (PositiveOnly) Name() string { return "positive-only" }

func (PositiveOnly) Init(p *port.Port) error {
    return p.SetupHooks(func(h *port.Hooks) {
        h.OnSignalsAdded(func(ctx context.Context, sc *port.SignalsAddedContext) error {
            for _, s := range sc.SignalsAdded {
                if n, ok := s.Payload().(int); !ok || n <= 0 {
                    return fmt.Errorf("port %s wants a positive int, got %v", sc.Port.Name(), s.Payload())
                }
            }
            return nil
        })
    })
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/S3Y8O_6N1oH) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/options/main.go)</sup>
<!-- /snippet -->

The indexed variants take port options too and give every port the same ones:
`component.WithIndexedInputs("in", 0, 3, port.WithPlugins(PositiveOnly{}))`. For a ready-made type
check, see [typecheck](Ready-made-plugins#typecheck-one-payload-type-per-port).

### Pre-built ports

Create a port yourself when you need it before the component exists, then attach it:

<!-- snippet: ports/prebuilt#body output -->
```go
dataPort, err := port.NewInput("data",
    port.WithDescription("Primary data input"),
    port.WithMeta("type", "primary"),
    port.WithMeta("priority", 1),
)
if err != nil {
    log.Fatal(err)
}
resultPort, err := port.NewOutput("result", port.WithDescription("Processing results"))
if err != nil {
    log.Fatal(err)
}
resultPort.Meta().Set("type", "data") // metadata can be set later, in place

c, err := component.New("processor")
if err != nil {
    log.Fatal(err)
}
fmt.Println(dataPort.ComponentName() == "") // a free port

if err := c.AttachInputPorts(dataPort); err != nil {
    log.Fatal(err)
}
if err := c.AttachOutputPorts(resultPort); err != nil {
    log.Fatal(err)
}
fmt.Println(dataPort.ComponentName())

// An output port is not an input, and a port belongs to one component.
other, _ := port.NewOutput("other")
fmt.Println(errors.Is(c.AttachInputPorts(other), port.ErrWrongPortDirection))
c2, _ := component.New("c2")
fmt.Println(errors.Is(c2.AttachInputPorts(dataPort), port.ErrAlreadyAttached))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/OapOS6x5QYo) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/prebuilt/main.go)</sup>

<details>
<summary>Output</summary>

```text
true
processor
true
true
```

</details>
<!-- /snippet -->

### Port options

| Option | Sets |
|---|---|
| `port.WithDescription(text)` | the description, shown by exporters and tools |
| `port.WithMeta(key, value)` | one metadata entry |
| `port.WithHooks(func(*port.Hooks))` | [port hooks](Hooks#port-hooks) |
| `port.WithPlugins(plugins...)` | [port plugins](Plugins#port-plugins) |

## Removing ports

Every way of adding ports has a reverse: `RemoveInputs` / `RemoveOutputs` (by name, for `AddInputs`
and `AddInput` alike), `RemoveIndexedInputs` / `RemoveIndexedOutputs` (same prefix and range) and
`DetachInputPorts` / `DetachOutputPorts` (by port).

<!-- snippet: ports/remove#body output -->
```go
c, err := component.New("processor", component.WithInputs("data", "control"))
if err != nil {
    log.Fatal(err)
}
control := c.InputByName("control")
_ = control.PutPayloads("stop")

if err := c.RemoveInputs("control"); err != nil {
    log.Fatal(err)
}
fmt.Println(c.InputByName("control") == nil)                     // gone from the component
fmt.Println(control.ComponentName() == "", control.HasSignals()) // a free port, signals kept

fmt.Println(c.RemoveInputs("data", "typo")) // an unknown name: nothing is removed
fmt.Println(c.Inputs().Len())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/yLnKcfSVX62) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/remove/main.go)</sup>

<details>
<summary>Output</summary>

```text
true
true true
cannot remove input port "typo": component "processor" has no such port
1
```

</details>
<!-- /snippet -->

A removed port is unpiped from both ends first, so nothing upstream delivers into it. It keeps its
signals, belongs to no component afterwards and can be attached to another. A name the component has
no port for is an error, and then nothing is removed. Like every structure change, removing ports
fails with `fmesh.ErrStructureLocked` while the mesh runs.

## What a port holds

| Part | Description |
|---|---|
| **Name** | Unique within the component's inputs (or outputs). |
| **Signal buffer** | Any number of signals, in insertion order (FIFO). There is no capacity limit. |
| **Pipes** | `Pipes()`: the destinations of an output, the sources of an input. |
| **Metadata** | String, bool and number entries. See [Metadata](Metadata#ports). |
| **Description** | Optional, `WithDescription`. |
| **Hooks and plugins** | Optional. See [Hooks](Hooks#port-hooks) and [Plugins](Plugins#port-plugins). |

A port belongs to at most one component: `ComponentName()` returns its name, or `""` for a free
port. Adding a port another component holds fails with `port.ErrAlreadyAttached`. Selections
(`ByNames`, `Filter`) are read-only `port.Group`s that never change which component a port belongs
to.

When several upstream components feed one input port, their signals arrive in upstream
component-name order. See [Ordering guarantees](Running-a-mesh#ordering-guarantees).

## Putting signals

<!-- snippet: ports/put#body output -->
```go
p, err := port.NewInput("in")
if err != nil {
    log.Fatal(err)
}
if err := p.PutSignals(signal.New("data"), signal.New(42)); err != nil { // signals
    log.Fatal(err)
}
if err := p.PutPayloads("more", 43); err != nil { // raw payloads
    log.Fatal(err)
}
if err := p.PutSignalGroups(signal.NewGroup(1, 2), signal.NewGroup(3)); err != nil { // whole groups
    log.Fatal(err)
}
fmt.Println(slices.Collect(p.Signals().Payloads()))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/85nCLM6Bzwt) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/put/main.go)</sup>

<details>
<summary>Output</summary>

```text
[data 42 more 43 1 2 3]
```

</details>
<!-- /snippet -->

All three return an error and fire the port's `OnSignalsAdded` hooks. A failing hook undoes the
put. Inside a hook of a running mesh, use `PutSignalGroupsContext(ctx, ...)` so the port hooks get
the run context.

## Forwarding signals

These helpers copy signals from one port to another **now**, inside an activation function. They do
not clear the source.

<!-- snippet: ports/forward#body output -->
```go
ctx := context.Background()
source := newPort("source")
_ = source.PutSignals(
    signal.New("alpha").WithMeta("type", "data"),
    signal.New("beta").WithMeta("type", "control"),
)

// Copy all signals
all := newPort("all")
if err := port.ForwardSignals(ctx, source, all); err != nil {
    log.Fatal(err)
}

// Copy only matching signals
data := newPort("data")
if err := port.ForwardWithFilter(ctx, source, data, signal.MetaEquals("type", "data")); err != nil {
    log.Fatal(err)
}

// Transform, then copy
upper := newPort("upper")
if err := port.ForwardWithMap(ctx, source, upper, func(s *signal.Signal) *signal.Signal {
    return s.MapPayload(func(p any) any { return strings.ToUpper(p.(string)) })
}); err != nil {
    log.Fatal(err)
}

for _, p := range []*port.Port{source, all, data, upper} {
    fmt.Println(p.Name(), slices.Collect(p.Signals().Payloads()))
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/Ya9uhJVILGV) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/forward/main.go)</sup>

<details>
<summary>Output</summary>

```text
source [alpha beta]
all [alpha beta]
data [alpha]
upper [ALPHA BETA]
```

</details>
<!-- /snippet -->

### Forwarding several pairs at once

`port.MultiForward` forwards a list of source/destination pairs and names the pair that failed:

<!-- snippet: ports/multiforward#body output -->
```go
outer, err := component.New("outer", component.WithInputs("time", "data"))
if err != nil {
    log.Fatal(err)
}
inner, err := component.New("inner", component.WithInputs("time", "data"))
if err != nil {
    log.Fatal(err)
}
_ = outer.InputByName("time").PutPayloads(1)
_ = outer.InputByName("data").PutPayloads("x")
ctx := context.Background()

err = port.MultiForward(ctx,
    port.Pair{From: outer.InputByName("time"), To: inner.InputByName("time")},
    port.Pair{From: outer.InputByName("data"), To: inner.InputByName("data")},
)
fmt.Println(err, inner.Inputs().SignalsCount())

// A nil port (here a typo in a name) is an error that names the pair, not a panic.
err = port.MultiForward(ctx,
    port.Pair{From: outer.InputByName("tmie"), To: inner.InputByName("time")},
)
fmt.Println(err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/WR6YindmE5c) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/multiforward/main.go)</sup>

<details>
<summary>Output</summary>

```text
<nil> 2
cannot forward: <missing port> -> time
```

</details>
<!-- /snippet -->

[`port.MultiPipe`](Pipes#wiring-many-pipes-at-once) does the same for pipes.

## Port hooks

Port hooks watch the signals and pipes of one port:

<!-- snippet: ports/hooks#body output -->
```go
c, err := component.New("sink",
    component.WithInput("data", port.WithHooks(func(h *port.Hooks) {
        h.OnSignalsAdded(func(ctx context.Context, hc *port.SignalsAddedContext) error {
            fmt.Printf("port %q received %d signal(s)\n", hc.Port.Name(), len(hc.SignalsAdded))
            return nil
        })
        h.OnClear(func(ctx context.Context, hc *port.ClearContext) error {
            fmt.Printf("port %q cleared %d signal(s)\n", hc.Port.Name(), hc.SignalsCleared)
            return nil
        })
    })),
)
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("data").PutPayloads(1, 2, 3)
_ = c.InputByName("data").Clear(context.Background())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/zhpE7P0bxgq) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/ports/hooks/main.go)</sup>

<details>
<summary>Output</summary>

```text
port "data" received 3 signal(s)
port "data" cleared 3 signal(s)
```

</details>
<!-- /snippet -->

Available: `OnSignalsAdded`, `OnSignalsDelivered`, `OnClear`, `OnInboundPipe`, `OnOutboundPipe`,
`OnInboundUnpipe`, `OnOutboundUnpipe`. Use them for tracing, validation, debugging and metrics. To
reuse a set of port hooks, wrap it in a [port plugin](Plugins#port-plugins). Full details:
[Hooks](Hooks#port-hooks).

## Errors

| Error | When |
|-------|------|
| `port.ErrInvalidPipeDirection` | `PipeTo` between two ports of the same direction |
| `port.ErrWrongPortDirection` | Attaching an output port as an input, or the reverse |
| `port.ErrNilPort` | A nil port passed to `PipeTo` or `Unpipe`, or used as a receiver |
| `port.ErrAlreadyAttached` | Adding or attaching a port another component holds |
| `port.ErrNotPiped` | `Unpipe` to a port this one has no pipe to |
| `port.ErrInvalidRangeForIndexedGroup` | A start index above the end index for indexed ports |

A lookup of an unknown port name returns `nil`: see
[Port lookups return nil](Caveats#port-lookups-return-nil).
