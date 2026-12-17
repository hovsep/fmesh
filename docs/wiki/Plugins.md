A plugin is a named bundle of setup code. You pass it to a constructor, and its `Init` runs once.
Whatever `Init` sets up (hooks, ports, metadata, pipes) becomes part of the object. Write a concern
once and attach it to any port, component or mesh without editing it.

Ready-made plugins (profiler, autowire, cron, feed, statestore, typecheck) are on their own page:
[Ready-made plugins](Ready-made-plugins).

| Level | Interface | Attach with | `Init` receives | Query |
|-------|-----------|-------------|-----------------|-------|
| Port | `port.Plugin` | `port.WithPlugins(...)` | `*port.Port` | `p.HasPlugin(name)` |
| Component | `component.Plugin` | `component.WithPlugins(...)` | `*component.Component` | `c.HasPlugin(name)` |
| Mesh | `fmesh.Plugin` | `fmesh.WithPlugins(...)` | `*fmesh.FMesh` | `fm.HasPlugin(name)` |

All three interfaces have the same two methods, `Name() string` and `Init(T) error`. Rules for
every level:

- **Names are unique.** Two plugins with one name is a construction error.
- **A failing `Init` fails construction.** `New` returns `nil` and the error.
- **`Init` runs in name order.** Plugins usually register hooks, and hooks run in registration
  order. Sorting keeps that order the same on every run.

API reference: [mesh](https://pkg.go.dev/github.com/hovsep/fmesh#Plugin),
[component](https://pkg.go.dev/github.com/hovsep/fmesh/component#Plugin),
[port](https://pkg.go.dev/github.com/hovsep/fmesh/port#Plugin).

## Port plugins

A port plugin is the place for a concern that belongs to one port: checking payloads, counting,
tracing what arrives. `Init` runs inside `port.NewInput` / `port.NewOutput`, after all other
options. This one refuses anything but a positive int:

<!-- snippet: plugins/port#plugin -->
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

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/lSjo6nmJJpX) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/plugins/port/main.go)</sup>
<!-- /snippet -->

Attach it to a declared port, to indexed ports, or to a port you build yourself:

<!-- snippet: plugins/port#body output -->
```go
c, err := component.New("counter",
    component.WithInput("count", port.WithPlugins(PositiveOnly{})),
)
if err != nil {
    log.Fatal(err)
}

// The same plugin on every indexed port, after construction too:
if err := c.AddIndexedInputs("in", 1, 3, port.WithPlugins(PositiveOnly{})); err != nil {
    log.Fatal(err)
}

// Or build the port first:
extra, err := port.NewInput("extra", port.WithPlugins(PositiveOnly{}))
if err != nil {
    log.Fatal(err)
}
if err := c.AttachInputPorts(extra); err != nil {
    log.Fatal(err)
}

fmt.Println(c.InputByName("in2").HasPlugin("positive-only"))
fmt.Println(c.InputByName("extra").PutPayloads(1, 0))
fmt.Println(c.InputByName("extra").HasSignals()) // the batch was rolled back
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/lSjo6nmJJpX) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/plugins/port/main.go)</sup>

<details>
<summary>Output</summary>

```text
true
onSignalsAdded hook failed: port extra wants a positive int
false
```

</details>
<!-- /snippet -->

A failing `OnSignalsAdded` hook rolls the port back, so a rejected batch never reaches the
component.

- **`Init` sees a port that belongs to no component.** `ComponentName()` is `""` there. Read it
  inside a hook, which runs once the port is attached.
- **One plugin value can initialize many ports.** Keep per-port state out of the plugin, or key
  it by port.

## Component plugins

`Init` runs inside `component.New`, after all other options. The component is complete, so a
plugin can add ports, metadata, state and hooks:

<!-- snippet: plugins/component#plugin -->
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
            base := ac.Component.State().GetOrDefault("base_price", 0.0).(float64)
            return ac.Component.OutputByName("price_out").PutPayloads(base * 2)
        })
    }); err != nil {
        return err
    }

    // Add metadata
    c.Meta().Set("plugin/price/version", "v1.2.4")
    return nil
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/E8noGnAzPOq) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/plugins/component/main.go)</sup>
<!-- /snippet -->

<!-- snippet: plugins/component#body output -->
```go
c, err := component.New("priced",
    component.WithInputs("i1"),
    component.WithOutputs("o1"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
    component.WithPlugins(PricePlugin{}),
)
if err != nil {
    log.Fatal(err)
}
fmt.Println(c.HasPlugin("price"), c.Inputs().Len(), c.Meta().ValueOrDefault("plugin/price/version", ""))

_ = c.InputByName("price_in").PutPayloads(true)
c.MaybeActivate(context.Background())
fmt.Println(c.OutputByName("price_out").Signals().FirstPayloadOrNil())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/E8noGnAzPOq) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/plugins/component/main.go)</sup>

<details>
<summary>Output</summary>

```text
true 2 v1.2.4
155
```

</details>
<!-- /snippet -->

Order inside `component.New`: **options, then plugin `Init`s, then `OnCreation` hooks.** So an
`OnCreation` hook a plugin registers still runs. Why `AfterActivation` checks for success first:
[Hooks: a hook that writes outputs](Hooks#a-hook-that-writes-outputs).

## Mesh plugins

A mesh plugin is the place for concerns that span the whole mesh: measuring, tracing, asserting,
wiring. `Init` runs inside `fmesh.New`, after the options.

> [!IMPORTANT]
> A mesh starts **empty**: `AddComponents` fills it later, so `Init` has no components to walk.
> Register an `OnComponentAdded` hook and instrument each component when it arrives.

<!-- snippet: plugins/mesh#plugin -->
```go
type ActivationCounter struct {
    count atomic.Int64
}

func (p *ActivationCounter) Name() string { return "activation-counter" }

func (p *ActivationCounter) Init(fm *fmesh.FMesh) error {
    // The mesh is empty here: instrument each component when it arrives.
    return fm.SetupHooks(func(h *fmesh.Hooks) {
        h.OnComponentAdded(func(ctx context.Context, added *fmesh.ComponentAddedContext) error {
            return added.Component.SetupHooks(func(ch *component.Hooks) {
                ch.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
                    p.count.Add(1) // component hooks run concurrently
                    return nil
                })
            })
        })
    })
}

func (p *ActivationCounter) Count() int64 { return p.count.Load() }
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/TYGYIZ_z6wM) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/plugins/mesh/main.go)</sup>
<!-- /snippet -->

<!-- snippet: plugins/mesh#body output -->
```go
counter := &ActivationCounter{}
fm, err := fmesh.New("mesh", fmesh.WithPlugins(counter))
if err != nil {
    log.Fatal(err)
}
a, b, c := relay("a"), relay("b"), relay("c")
if err := fm.AddComponents(a, b, c); err != nil {
    log.Fatal(err)
}
_ = a.OutputByName("out").PipeTo(b.InputByName("in"), c.InputByName("in"))
_ = a.InputByName("in").PutPayloads(1, 2)

if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
fmt.Println(fm.HasPlugin("activation-counter"), counter.Count())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/TYGYIZ_z6wM) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/plugins/mesh/main.go)</sup>

<details>
<summary>Output</summary>

```text
true 3
```

</details>
<!-- /snippet -->

The plugin sees every activation in the mesh, and no component knows about it. Two consequences:

- **A component is looked at only when it is added.** Ports added later with
  `AddInputs`/`AddOutputs` are invisible to the plugin. Declare ports in `component.New`.
- **Component hooks run concurrently.** Guard shared state. When timing, read the clock
  *outside* your lock, or each component is charged for the others' lock contention.

A plugin you never touch again reads best as an option that adds it, as the hub plugins do
(`autowire.WithBroadcast`, `feed.WithChannel`, `typecheck.WithType`). One you query afterwards,
like the counter above or the profiler, is a value you keep and pass to `WithPlugins`.

## Choosing a level

| You want to... | Use |
|----------------|-----|
| Check, count or trace what one port receives | Port plugin |
| Give one kind of component extra ports, state or behavior | Component plugin |
| Observe or wire *every* component without touching any | Mesh plugin + `OnComponentAdded` |
| React to an event in one mesh, once | A plain hook: [Hooks](Hooks) |

A plugin pays off when the setup is reusable. For a one-off, call `SetupHooks` directly.
Exporters only read a mesh, so they are plain values, not plugins: see [Export](Export).
