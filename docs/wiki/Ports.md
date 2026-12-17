## Overview

Ports are the connection points of components. Components never talk to each other directly (unlike the actor model, e.g. Akka). They only send and receive signals through their own ports.

A component does not know where its signals go. This keeps each component self-contained and reusable.

Full API: [port package](https://pkg.go.dev/github.com/hovsep/fmesh/port).

## Types of ports

- **Input ports** receive signals for the component to process.
- **Output ports** send signals to connected components.

Both are the same type, [`port.Port`](https://pkg.go.dev/github.com/hovsep/fmesh/port#Port). Each port has a `Direction`: `DirectionIn`, `DirectionOut`, or `DirectionUndefined` (misconfigured). Use `IsInput()` / `IsOutput()` to check it.

A pipe always goes from an output port to an input port. `PipeTo` between two inputs or two outputs returns `port.ErrInvalidPipeDirection`.

## Creating ports

### By name (common)

Use component options or methods:

```go
c, err := component.New("processor",
    component.WithInputs("data", "config"),
    component.WithOutputs("result", "logs"),
    component.WithActivationFunc(myFunc),
)

// Or after construction
err = c.AddInputs("control")
err = c.AddOutputs("debug")
```

### One port with port options

`WithInput` / `WithOutput` create one port and pass port options to it (description, metadata,
hooks, plugins). After construction, use `AddInput` / `AddOutput`:

```go
c, err := component.New("counter",
    component.WithInput("count",
        port.WithDescription("Items to count"),
        port.WithPlugins(PositiveOnly{}),
    ),
    component.WithOutputs("total"),
    component.WithActivationFunc(myFunc),
)

err = c.AddOutput("debug", port.WithMeta("level", "trace"))
```

The indexed variants take port options too, and give every port the same ones:
`component.WithIndexedInputs("in", 0, 3, port.WithPlugins(PositiveOnly{}))`.

### Directly (pre-built ports)

Create ports yourself when you need the port before the component exists, then attach them:

```go
dataPort, err := port.NewInput("data",
    port.WithDescription("Primary data input"),
    port.WithMeta("type", "primary"),
    port.WithMeta("priority", 1),
)

resultPort, err := port.NewOutput("result", port.WithDescription("Processing results"))
resultPort.Meta().Set("type", "data") // metadata can also be set later, in place

c, err := component.New("processor", component.WithActivationFunc(myFunc))
err = c.AttachInputPorts(dataPort)
err = c.AttachOutputPorts(resultPort)
```

Attaching an output port as an input (or the reverse) returns `port.ErrWrongPortDirection`.

## Removing ports

Every way of adding ports has a reverse: `RemoveInputs` / `RemoveOutputs` (by name, for
`AddInputs` and `AddInput` alike), `RemoveIndexedInputs` / `RemoveIndexedOutputs` (same prefix and
range as the `AddIndexed*` call) and
`DetachInputPorts` / `DetachOutputPorts` (by port).

```go
err := c.RemoveInputs("control")
```

A removed port is unpiped from both ends first, so nothing upstream delivers into it. It keeps its
signals, belongs to no component afterwards and can be attached to another. A name the component
has no port for is an error, and then nothing is removed. Like every structure change, removing
ports fails with `fmesh.ErrStructureLocked` while the mesh runs.

## Internal structure

Each port has:

| Part | Description |
|---|---|
| **Name** | Unique within the component's inputs (or outputs). |
| **Signal buffer** | Holds any number of signals, in insertion order (FIFO). |
| **Pipes** | The outbound connections to other ports. |
| **Metadata** | String, bool and numeric entries. See [Metadata](https://github.com/hovsep/fmesh/wiki/202.-Metadata). |
| **Description** | Optional, set with `WithDescription`. |
| **Plugins** | Optional, added with `WithPlugins`. See [Plugins](https://github.com/hovsep/fmesh/wiki/502.-Plugins#port-plugins). |

A port belongs to at most one component. `ComponentName()` returns its name, or `""` for a free port. Adding a port that another component holds fails with `port.ErrAlreadyAttached`; remove it there first. Selections (`ByNames`, `Filter`) are read-only `port.Group`s and never change which component a port belongs to.

When several upstream components feed one input port, their signals arrive in upstream component-name order. See [Scheduling rules](https://github.com/hovsep/fmesh/wiki/401.-Scheduling-rules) for all ordering guarantees.

## Adding signals

```go
err := p.PutSignals(signal.New("data"), signal.New(42)) // signals
err = p.PutPayloads("data", 42)                          // raw payloads
err = p.PutSignalGroups(group1, group2)                  // all signals of the groups
```

All three return an error and fire the port's `OnSignalsAdded` hook.

## Signal forwarding helpers

These functions copy signals from one port to another **now**. They do not clear the source.

```go
// Copy all signals
err := port.ForwardSignals(ctx, source, dest)

// Copy only matching signals
err = port.ForwardWithFilter(ctx, source, dest, signal.MetaEquals("type", "data"))

// Transform, then copy
err = port.ForwardWithMap(ctx, source, dest, func(s *signal.Signal) *signal.Signal {
    return s.MapPayload(func(p any) any { return strings.ToUpper(p.(string)) })
})
```

### Forwarding several pairs at once

`port.MultiForward` forwards a list of source/destination pairs and names the pair that failed:

```go
err := port.MultiForward(ctx,
    port.Pair{From: outer.InputByName("time"), To: inner.InputByName("time")},
    port.Pair{From: outer.InputByName("data"), To: inner.InputByName("data")},
)
```

- A failure names both ends: `forwarding time -> time: ...`.
- A nil port is an error, not a panic: `cannot forward: <missing port> -> time`. So a typo in a port name shows up as an error that names the pair.

[MultiPipe](https://github.com/hovsep/fmesh/wiki/303.-Pipes#wiring-many-pipes-at-once) does the same for pipes.

## Port errors

| Error | When |
|-------|------|
| `ErrInvalidPipeDirection` | `PipeTo` between two ports of the same direction |
| `ErrWrongPortDirection` | Attaching an output port as an input, or the reverse |
| `ErrNilPort` | A nil port passed to `PipeTo` or `Unpipe`, or a nil port used as a receiver |
| `ErrAlreadyAttached` | Adding or attaching a port that another component holds |
| `ErrNotPiped` | `Unpipe` to a port this one is not piped to |
| `ErrInvalidRangeForIndexedGroup` | Invalid index range when creating indexed ports |

A lookup of an unknown port name returns `nil`: see [Port lookups return nil](https://github.com/hovsep/fmesh/wiki/603.-Caveats#port-lookups-return-nil).

## Port hooks

Port hooks watch signal operations on one port:

```go
err := c.InputByName("data").SetupHooks(func(h *port.Hooks) {
    h.OnSignalsAdded(func(ctx context.Context, hc *port.SignalsAddedContext) error {
        fmt.Printf("port %q received %d signals\n", hc.Port.Name(), len(hc.SignalsAdded))
        return nil
    })
})
```

Available: `OnSignalsAdded`, `OnSignalsDelivered`, `OnClear`, `OnInboundPipe`, `OnOutboundPipe`, `OnInboundUnpipe`, `OnOutboundUnpipe`. Use them for tracing, validation, debugging and metrics. Full details: [Hooks](https://github.com/hovsep/fmesh/wiki/501.-Hooks).

To reuse a set of port hooks, wrap it in a port plugin and pass it to the constructor with
`port.WithPlugins`. See [Plugins — Port plugins](https://github.com/hovsep/fmesh/wiki/502.-Plugins#port-plugins).

## Groups and collections

Two types hold many ports:

- **`port.Collection`**: ports by name. A component's `Inputs()` and `Outputs()` are collections.
- **`port.Group`**: an ordered list of ports. A port's pipes are a group, `p.Pipes()`: destinations of an output, sources of an input.

Both share the common read API (`All`, `Filter`, `Find`, ...). See [Collections and Groups](https://github.com/hovsep/fmesh/wiki/203.-Collections-and-Groups).

To create indexed ports (`worker0 .. worker3`) on a component, see [Indexed ports](https://github.com/hovsep/fmesh/wiki/301.-Component#indexed-ports).
