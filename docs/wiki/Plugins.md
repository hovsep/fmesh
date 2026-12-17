## Overview

A plugin is a named bundle of setup code. You pass it to a constructor, and its `Init` runs once.
Whatever `Init` sets up — hooks, ports, metadata, pipes — becomes part of the object.

The value of a plugin: you write a concern once and attach it to any port, component or mesh,
without editing it.

| Level | Interface | Attach with | `Init` receives | Query |
|-------|-----------|-------------|-----------------|-------|
| Port | `port.Plugin` | `port.WithPlugins(...)` | `*port.Port` | `p.HasPlugin(name)` |
| Component | `component.Plugin` | `component.WithPlugins(...)` | `*component.Component` | `c.HasPlugin(name)` |
| Mesh | `fmesh.Plugin` | `fmesh.WithPlugins(...)` | `*fmesh.FMesh` | `fm.HasPlugin(name)` |

All three interfaces have two methods:

```go
Name() string
Init(T) error
```

Rules for every level:

- **Names are unique.** Two plugins with one name is a construction error.
- **A failing `Init` fails construction.** `New` returns `nil` and the error.
- **`Init` runs in name order.** Plugins usually register hooks, and hooks run in registration
  order. Sorting keeps that order the same on every run.

---

## Port plugins

A port plugin is the place for a concern that belongs to one port: checking payloads, counting,
tracing what arrives. `Init` runs inside `port.NewInput` / `port.NewOutput`, after all other
options:

```go
type PositiveOnly struct{}

func (PositiveOnly) Name() string { return "positive-only" }

func (PositiveOnly) Init(p *port.Port) error {
    return p.SetupHooks(func(h *port.Hooks) {
        h.OnSignalsAdded(func(ctx context.Context, sc *port.SignalsAddedContext) error {
            for _, s := range sc.SignalsAdded {
                if n, ok := s.Payload().(int); !ok || n <= 0 {
                    return fmt.Errorf("port %s wants a positive int", sc.Port.Name())
                }
            }
            return nil
        })
    })
}
```

```go
c, err := component.New("counter",
    component.WithInput("count", port.WithPlugins(PositiveOnly{})),
    component.WithActivationFunc(myLogic),
)

// Same for every indexed port, after construction too:
err = c.AddIndexedInputs("in", 1, 3, port.WithPlugins(PositiveOnly{}))

// Or build the port first:
in, err := port.NewInput("extra", port.WithPlugins(PositiveOnly{}))
err = c.AttachInputPorts(in)
```

A failing `OnSignalsAdded` hook rolls the port back, so a rejected batch never reaches the
component.

- **`Init` sees a port that belongs to no component.** `ComponentName()` is `""` there. Read it
  inside a hook, which runs once the port is attached.
- **One plugin value can initialize many ports.** Keep per-port state out of the plugin, or key
  it by port.

---

## Component plugins

`Init` runs inside `component.New`, after all other options. The component is complete, so a
plugin can add ports, metadata, state and hooks:

```go
type PricePlugin struct{}

func (PricePlugin) Name() string { return "price" }

func (PricePlugin) Init(c *component.Component) error {
    // Add ports
    if err := c.AddInputs("price_in"); err != nil {
        return err
    }
    if err := c.AddOutputs("price_out"); err != nil {
        return err
    }

    // Add behavior
    if err := c.SetupHooks(func(h *component.Hooks) {
        h.OnCreation(func(ctx context.Context, this *component.Component) error {
            this.State().Set("base_price", 77.5)
            return nil
        })
        // Emit only after the component's own function succeeded.
        h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
            if ac.Result.Code() != component.ActivationCodeOK {
                return nil
            }
            return ac.Component.OutputByName("price_out").PutPayloads(999.0)
        })
    }); err != nil {
        return err
    }

    // Add metadata
    c.Meta().Set("plugin/price/version", "v1.2.4")
    return nil
}
```

```go
c, err := component.New("priced",
    component.WithInputs("i1"),
    component.WithOutputs("o1"),
    component.WithActivationFunc(myLogic),
    component.WithPlugins(PricePlugin{}),
)
```

Order inside `component.New`: **options → plugin `Init`s → `OnCreation` hooks.** So an
`OnCreation` hook registered by a plugin still runs.

Why `AfterActivation` with a success check: see
[Hooks — A hook that writes outputs](https://github.com/hovsep/fmesh/wiki/501.-Hooks#a-hook-that-writes-outputs).

---

## Mesh plugins

A mesh plugin is the place for concerns that span the whole mesh: measuring, tracing, asserting,
wiring. `Init` runs inside `fmesh.New`, after the options.

### You cannot walk components in `Init`

A mesh starts **empty**. `AddComponents` fills it later, so at `Init` time there is nothing to walk:

```go
func (p *MyPlugin) Init(fm *fmesh.FMesh) error {
    for c := range fm.Components().All() { ... } // always empty here
    return nil
}
```

Instead, register an `OnComponentAdded` hook and instrument each component **when it arrives**:

```go
type ActivationCounter struct {
    count atomic.Int64
}

func (p *ActivationCounter) Name() string { return "activation-counter" }

func (p *ActivationCounter) Init(fm *fmesh.FMesh) error {
    return fm.SetupHooks(func(h *fmesh.Hooks) {
        h.OnComponentAdded(func(ctx context.Context, added *fmesh.ComponentAddedContext) error {
            return added.Component.SetupHooks(func(ch *component.Hooks) {
                ch.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
                    p.count.Add(1)
                    return nil
                })
            })
        })
    })
}

func (p *ActivationCounter) Count() int64 { return p.count.Load() }
```

```go
counter := &ActivationCounter{}
fm, err := fmesh.New("mesh", fmesh.WithPlugins(counter))
// ... AddComponents, Run ...
fmt.Println(counter.Count())
```

The plugin sees every activation in the mesh, and no component knows about it.

Two consequences:

- **A component is looked at only when it is added.** Ports added later with
  `AddInputs`/`AddOutputs` are invisible to the plugin. Declare ports in `component.New`.
- **Component hooks run concurrently.** Guard shared state. When timing, read the clock
  *outside* your lock, or each component is charged for the others' lock contention.

---

## Ready-made plugins in fmesh-hub

Ready-made plugins live in [fmesh-hub](https://github.com/hovsep/fmesh-hub), each its own Go
module with its own README and its own version:

| Module | Level | What it does |
|--------|-------|--------------|
| [`plugins/profiler`](https://github.com/hovsep/fmesh-hub/tree/main/plugins/profiler) | mesh | Times runs, cycles and each component's activations |
| [`plugins/autowire`](https://github.com/hovsep/fmesh-hub/tree/main/plugins/autowire) | mesh | Pipes components together by port-naming convention |
| [`plugins/cron`](https://github.com/hovsep/fmesh-hub/tree/main/plugins/cron) | mesh | Runs jobs every N-th cycle, at given cycles or when a predicate on the cycle number holds (`cron.WithSchedules`) |
| [`plugins/feed`](https://github.com/hovsep/fmesh-hub/tree/main/plugins/feed) | mesh | Delivers signals from a channel into a running mesh, between cycles (`feed.WithChannel`) |
| [`plugins/statestore`](https://github.com/hovsep/fmesh-hub/tree/main/plugins/statestore) | component | Keeps a component's `State` in a store, loaded before and committed after each activation (`statestore.WithStore`) |
| [`plugins/statestore-files`](https://github.com/hovsep/fmesh-hub/tree/main/plugins/statestore-files) | component | A `statestore` store that keeps `State` in files, one per scope (`files.WithStore(dir)`) |
| [`plugins/typecheck`](https://github.com/hovsep/fmesh-hub/tree/main/plugins/typecheck) | port | Rejects payloads that are not a given type (`typecheck.WithType[T]()`) |

```bash
go get github.com/hovsep/fmesh-hub/plugins/profiler  # or /autowire, /cron, /feed, /statestore, /statestore-files, /typecheck
```

```go
import (
    "github.com/hovsep/fmesh-hub/plugins/autowire"
    "github.com/hovsep/fmesh-hub/plugins/profiler"
)

prof := profiler.New()
fm, err := fmesh.New("mesh",
    fmesh.WithPlugins(prof),
    autowire.WithBroadcast("time"),
)
```

A hub plugin whose value you never touch again comes as a mesh or port option that adds it
(`autowire.WithBroadcast`, `feed.WithChannel`, `typecheck.WithType`). One you query afterwards, such as the profiler,
is a value you pass to `fmesh.WithPlugins` and keep.

A plugin adds behavior to a run through hooks. Exporters only read a mesh, so they are plain
values, not plugins: see [701. Export](https://github.com/hovsep/fmesh/wiki/701.-Export).

### profiler at a glance

`profiler.Profiler` times whole runs, single cycles, and each component's activations. The
per-component numbers are its main value: a Go CPU profile of a mesh is mostly scheduler work and
barely separates one component from another.

- Timing is on by default. Opt-in modes add per-pipe throughput and a per-cycle timeline.
- Every number belongs to the mesh; nothing process-wide is measured.
- Each activation runs with the `runtime/pprof` labels `fmesh.mesh` and `fmesh.component`, so you
  can focus a CPU profile on one component.

```go
prof := profiler.New() // timing only; profiler.New(profiler.ModeAll) measures everything

fm, err := fmesh.New("mesh", fmesh.WithPlugins(prof))
// ... AddComponents, Run ...

fmt.Println(prof.Report())
```

| Call | Returns |
|------|---------|
| `profiler.New(modes...)` | The plugin. Modes: `ModeTiming` (default), `ModeThroughput`, `ModeTimeline`, `ModeAll` |
| `Report()` | A printable summary of everything measured |
| `Runs()`, `Cycles()` | A `Stat` (`Count`, `Total`, `Min`, `Max`, `Avg()`) for whole runs / single cycles |
| `Components()`, `TopN(n)` | Per-component stats; `TopN` sorts by activation count |
| `Pipes()`, `TopNPipes(n)` | Per-pipe signal flow (`ModeThroughput`) |
| `Timeline()` | One `CycleRecord` per cycle (`ModeTimeline`); bound it with `SetTimelineLimit(n)` |
| `Reset()` | Clears every measurement |

Modes, costs, accessors and the timeline are in the
[package README](https://github.com/hovsep/fmesh-hub/blob/main/plugins/profiler/README.md) and
[godoc](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/profiler).

### autowire — pipes by naming convention

Large meshes have a lot of obvious wiring: everything that keeps time gets the clock. Writing it
by hand is a list to maintain, and a forgotten pipe fails silently — the component just waits for
input that never comes.

`autowire` derives the pipes from a rule. The rule maps an output port to the name of the input
port that should receive it. Each rule is a mesh option that adds a plugin:

```go
fm, err := fmesh.New("mesh", autowire.WithBroadcast("time"))

// No PipeTo calls: every input named "time" is wired to every output named "time".
err = fm.AddComponents(clock, heart, lung)
```

| Option | Rule |
|--------|------|
| `autowire.WithBroadcast("time")` | every output named `time` → every input named `time` |
| `autowire.WithBroadcastAs("tick", "time")` | every output named `tick` → every input named `time` |
| `autowire.WithPrefixed("env_")` | an output → the input named `<prefix><component>_<port>`, e.g. `env_sun_uvi` |
| `autowire.WithRule("name", func(source *component.Component, output *port.Port) string {...})` | your own rule; return `""` to skip |

- Wiring works **in both directions** on every arrival: a new component's inputs get the existing
  outputs, and its outputs reach the existing inputs. So the order of `AddComponents` does not matter.
- One rule per plugin. For several rules, pass several options. Each plugin has its own name, so
  they coexist, and a pair matched by two rules is wired once.
- A component is never wired to **itself**. For a loopback, use `c.LoopbackPipe(out, in)`.
- Ports must exist **before** `AddComponents`.

```go
fm, err := fmesh.New("habitat",
    autowire.WithBroadcastAs("tick", "time"),
    autowire.WithPrefixed("env_"),
)
```

---

## Choosing a level

| You want to... | Use |
|----------------|-----|
| Check, count or trace what one port receives | Port plugin |
| Give one kind of component extra ports, state or behavior | Component plugin |
| Observe or wire *every* component without touching any | Mesh plugin + `OnComponentAdded` |
| React to an event in one mesh, once | A plain hook — see [501. Hooks](https://github.com/hovsep/fmesh/wiki/501.-Hooks) |

A plugin pays off when the setup is reusable. For a one-off, call `SetupHooks` directly.

---

API reference: [FMesh](https://pkg.go.dev/github.com/hovsep/fmesh#Plugin),
[Port](https://pkg.go.dev/github.com/hovsep/fmesh/port#Plugin),
[Component](https://pkg.go.dev/github.com/hovsep/fmesh/component#Plugin),
[profiler](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/profiler),
[autowire](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/autowire),
[cron](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/cron),
[feed](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/feed),
[typecheck](https://pkg.go.dev/github.com/hovsep/fmesh-hub/plugins/typecheck),
[export](https://github.com/hovsep/fmesh-hub/tree/main/export).
