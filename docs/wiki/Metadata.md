Signals, signal groups, components, ports, port groups, collections, cycles and the mesh all carry
a **metadata store**, `*meta.Meta`. It maps string keys to simple values. Use it to route, filter
and debug without touching the payload. The idea comes from Kubernetes labels.

One store, one key space, simple value types:

- **string**: `"priority": "high"`
- **bool**: `"critical": true`
- **any Go integer or float**: `"retries": 3`, `"weight": 0.85`, `"size": uint64(1024)`
- **your own types built on these**: `"temp": Celsius(36.6)`, `"state": Status("ready")`

Writes infer the type from the value. Reads name it at the call site. Full API:
[meta package](https://pkg.go.dev/github.com/hovsep/fmesh/meta).

## Core API

<!-- snippet: metadata/core#body output -->
```go
m := meta.New()

// Write (add or update). The type comes from the value.
m.Set("env", "prod")
m.Set("weight", 0.85)
m.Set("retries", 3)
m.Set("critical", true)
m.SetMany(map[string]string{"region": "us-west", "tier": "backend"})
m.SetMany(map[string]float64{"latency_ms": 42, "load": 0.7})

// Read: name the type you expect.
env, err := m.Value[string]("env") // an error if absent or not a string
fmt.Println(env, err)
n, err := m.Value[int]("retries")
fmt.Println(n, err)

// Read: the type comes from the default or the comparison value.
fmt.Println(m.ValueOrDefault("region", "unknown"))
fmt.Println(m.ValueOrDefault("zone", "unknown"))
fmt.Println(m.ValueIs("env", "prod"), m.ValueIs("retries", 0))

// Presence
fmt.Println(m.Has("env"), m.Has("env", "weight"), m.HasAny("dev", "staging"))

// Shape
fmt.Println(m.Keys()) // sorted
fmt.Println(m.Len(), m.IsEmpty())

// Remove: missing keys are ignored.
m.Remove("load", "tier", "nope")

// New stores; the receiver does not change.
clone := m.Clone()
onlyStrings := m.Filter(func(key string, value any) bool {
    _, ok := value.(string)
    return ok
})
fmt.Println(clone.Len(), onlyStrings.Keys())

// Write methods return the store, so they chain.
m.Clear().Set("a", "1").Set("b", 2.0)
fmt.Println(m.All())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/LY5uBJnVpXz) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/core/main.go)</sup>

<details>
<summary>Output</summary>

```text
prod <nil>
3 <nil>
us-west
unknown
true false
true true false
[critical env latency_ms load region retries tier weight]
8 false
6 [env region]
map[a:1 b:2]
```

</details>
<!-- /snippet -->

## Rules the compiler and the store enforce

**Only simple types.** `string`, `bool`, every Go integer and float type, and your own types built
on them. Structs, slices and maps do not compile:

```text
m.Set("tags", []string{"a"})
// []string does not satisfy meta.Value ([]string missing in ~int | ~int8 | ... | ~string | ~bool)
```

**Numbers are not converted.** An entry reads back only as the type it was written with. An untyped
`3` is an `int`, and `3.0` is a `float64`:

<!-- snippet: metadata/types#body output -->
```go
m := meta.New()

m.Set("count", 3)            // stored as int
m.Set("ratio", float32(0.5)) // stored as float32
m.Set("temp", Celsius(36.6)) // stored as Celsius

// Numbers are not converted: an entry reads back only as the type it was written with.
fmt.Println(m.Value[int]("count"))
fmt.Println(m.Value[int64]("count"))
fmt.Println(m.ValueOrDefault("count", 0))   // the entry
fmt.Println(m.ValueOrDefault("count", 0.0)) // the default: the entry is an int

// Your own types read as themselves.
fmt.Println(m.Value[Celsius]("temp"))
fmt.Println(m.Value[float64]("temp"))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/3gYKxScwov8) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/types/main.go)</sup>

<details>
<summary>Output</summary>

```text
3 <nil>
0 meta "count" holds int, not int64
3
0
36.6 <nil>
0 meta "temp" holds main.Celsius, not float64
```

</details>
<!-- /snippet -->

Pick one type per key and use it on both sides.

**A key holds one type at a time.** Writing another type replaces the entry. A read with the wrong
type is an error from `Value`; for `ValueOrDefault` and `ValueIs` it is the same as a missing key:

<!-- snippet: metadata/one-type#body output -->
```go
m := meta.New()
m.Set("port", "8080")

// A read with the wrong type is an error from Value,
// and the same as a missing key for ValueOrDefault and ValueIs.
_, err := m.Value[float64]("port")
fmt.Println(err)
fmt.Println(m.ValueOrDefault("port", 0.0))
fmt.Println(m.ValueIs("port", 8080.0))

// Writing another type replaces the entry.
m.Set("port", 8080.0)
fmt.Println(m.ValueIs("port", 8080.0))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/oxLuUlIWAXs) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/one-type/main.go)</sup>

<details>
<summary>Output</summary>

```text
meta "port" holds string, not float64
0
false
true
```

</details>
<!-- /snippet -->

## Copy-on-write or live

| Entity | Style | Add one | Add many | Remove | Replace all |
|--------|-------|---------|----------|--------|-------------|
| `signal.Signal` | Copy-on-write | `WithMeta(k, v)` | `WithMetaMany(map)` | `WithoutMeta(keys...)` | `WithoutMeta(s.Meta().Keys()...).WithMetaMany(map)` |
| `signal.Group` (its own store) | Copy-on-write | `WithMeta(k, v)` | | | |
| Everything else | Mutating, through the store | `Meta().Set(k, v)` | `Meta().SetMany(map)` | `Meta().Remove(keys...)` | `Meta().Clear().SetMany(map)` |

- **Signals and signal groups** are immutable. `With*` returns a new value: assign it. Their
  `Meta()` returns a **copy**, so changing it changes nothing.
- **Everything else** (components, ports, the mesh, cycles, collections) mutates in place. These
  types have no metadata methods of their own; `Meta()` returns the live store.

So `With*` has one meaning across the whole API: it returns something new.

## Signals

<!-- snippet: metadata/signal#body output -->
```go
sig := signal.New("temperature: 25°C").WithMetaMany(map[string]string{
    "source":   "sensor1",
    "type":     "temperature",
    "priority": "normal",
})

// Chain, and assign the result.
sig = sig.WithMeta("processed", true).WithMeta("confidence", 0.97)

fmt.Println(sig.Meta().ValueIs("priority", "high"))
fmt.Println(sig.Meta().ValueOrDefault("priority", "normal"))
fmt.Println(sig.Meta().ValueOrDefault("confidence", 0.0))

// Replace all: remove every key, then set the new ones.
sig = sig.WithoutMeta(sig.Meta().Keys()...).WithMetaMany(map[string]string{"source": "replay"})
fmt.Println(sig.Meta().All())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/k1e2zaUWbjD) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/signal/main.go)</sup>

<details>
<summary>Output</summary>

```text
false
normal
0.97
map[source:replay]
```

</details>
<!-- /snippet -->

Metadata travels with the signal through pipes, which makes it a good way to track data across the
mesh. Filter on it with the [predicate helpers](Signals#predicates).

## Components

Set entries at construction with `component.WithMeta`, then use the live store:

<!-- snippet: metadata/live-store#body output -->
```go
c, err := component.New("processor",
    component.WithMeta("layer", "business-logic"),
    component.WithMeta("weight", 0.5),
)
if err != nil {
    log.Fatal(err)
}

// Components, ports, the mesh and cycles mutate in place: Meta() is the live store.
c.Meta().Set("version", "2.0").Set("owner", "team-a")
fmt.Println(c.Meta().Keys())

c.Meta().Clear().SetMany(map[string]string{"layer": "business-logic", "criticality": "high"})
fmt.Println(c.Meta().All())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/1sLuXqK2EBi) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/live-store/main.go)</sup>

<details>
<summary>Output</summary>

```text
[layer owner version weight]
map[criticality:high layer:business-logic]
```

</details>
<!-- /snippet -->

Find components by metadata, so orchestration code does not depend on names:

<!-- snippet: metadata/find-components#body output -->
```go
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
for _, spec := range []struct{ name, criticality string }{
    {"billing", "high"}, {"emails", "low"}, {"ledger", "high"},
} {
    c, err := component.New(spec.name,
        component.WithMeta("criticality", spec.criticality),
        component.WithActivationFunc(func(context.Context, *component.Component) error { return nil }),
    )
    if err != nil {
        log.Fatal(err)
    }
    if err := fm.AddComponents(c); err != nil {
        log.Fatal(err)
    }
}

critical := fm.Components().Filter(func(c *component.Component) bool {
    return c.Meta().ValueIs("criticality", "high")
})
for c := range critical.All() {
    fmt.Println(c.Name())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/ALITOUHV6VM) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/find-components/main.go)</sup>

<details>
<summary>Output</summary>

```text
billing
ledger
```

</details>
<!-- /snippet -->

## Ports

`port.WithMeta` works wherever a port is created: in `port.NewInput`, `port.NewOutput`, or through
`component.WithInput` and `AddInput`:

<!-- snippet: metadata/ports#body output -->
```go
c, err := component.New("reader",
    component.WithInput("data",
        port.WithMeta("type", "primary"),
        port.WithMeta("required", true),
    ),
    component.WithInput("config", port.WithMeta("required", false)),
)
if err != nil {
    log.Fatal(err)
}

c.InputByName("config").Meta().
    Set("type", "configuration").
    Set("reload", "on-change")

required := c.Inputs().Filter(func(p *port.Port) bool {
    return p.Meta().ValueIs("required", true)
})
for p := range required.All() {
    fmt.Println(p.Name(), p.Meta().ValueOrDefault("type", ""))
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/LI3vZ_SUxrl) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/ports/main.go)</sup>

<details>
<summary>Output</summary>

```text
data primary
```

</details>
<!-- /snippet -->

## Groups and collections

Every group and collection has its **own** store, separate from its contents. `signal.Group` also
has methods that touch every signal inside. All of them are copy-on-write:

<!-- snippet: metadata/group#body output -->
```go
g := signal.NewGroup("a", "b", "c")

// On every signal in the group (copy-on-write)
tagged := g.WithMetaOnEach("batch", "2026-12-17").WithMetaOnEach("draft", true)
tagged = tagged.WithoutMetaOnEach("draft")

// On the group's own store, separate from its signals
tagged = tagged.WithMeta("source", "pipeline")

fmt.Println(tagged.First().Meta().All())
fmt.Println(tagged.Meta().All())
fmt.Println(g.First().Meta().IsEmpty()) // the original group never changes
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/jVuOlSZso2j) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/group/main.go)</sup>

<details>
<summary>Output</summary>

```text
map[batch:2026-12-17]
map[source:pipeline]
true
```

</details>
<!-- /snippet -->

The mutating containers (`port.Collection`, `component.Collection`, `port.Group`, `component.Group`,
`cycle.Group`) have no batch methods. Loop over `All()` and use each element's own store.

## Common uses

### Priority-based routing

A router with one output per destination, deciding per signal:

<!-- snippet: metadata/router#body output -->
```go
router, err := component.New("router",
    component.WithInputs("in"),
    component.WithOutputs("high", "low", "normal"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        for sig := range this.InputByName("in").Signals().All() {
            out := "normal"
            if p := sig.Meta().ValueOrDefault("priority", "normal"); p == "high" || p == "low" {
                out = p
            }
            if err := this.OutputByName(out).PutSignals(sig); err != nil {
                return err
            }
        }
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}

// Try it without a mesh: put signals, activate once, read the outputs.
if err := router.InputByName("in").PutSignals(
    signal.New("disk full").WithMeta("priority", "high"),
    signal.New("cpu at 60%"),
    signal.New("nightly backup done").WithMeta("priority", "low"),
); err != nil {
    log.Fatal(err)
}
router.MaybeActivate(context.Background())

for _, name := range []string{"high", "normal", "low"} {
    fmt.Println(name, router.OutputByName(name).Signals().FirstPayloadOrNil())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/PU369emWNXy) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/router/main.go)</sup>

<details>
<summary>Output</summary>

```text
high disk full
normal cpu at 60%
low nightly backup done
```

</details>
<!-- /snippet -->

`MaybeActivate` runs one activation without a mesh, which makes a component easy to try out and
[test](Testing).

### Measurements next to tags

<!-- snippet: metadata/measurements#body output -->
```go
// The payload is a type tag; the numbers live in metadata.
sig := signal.New("air").
    WithMeta("category", "gas").
    WithMeta("temperature", 26.4).
    WithMeta("humidity", 0.55)

if sig.Meta().ValueIs("category", "gas") {
    fmt.Println(sig.Meta().ValueOrDefault("temperature", 0.0))
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/OXswrRjDPFL) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/metadata/measurements/main.go)</sup>

<details>
<summary>Output</summary>

```text
26.4
```

</details>
<!-- /snippet -->

## Best practices

- **Consistent key names**, for example `app.name`, `app.version`, `app.environment`.
- **Payload for data, metadata for context.** Keep the store small: every copy-on-write step clones
  it.
- **One type per key across the mesh.** The store does not know that `"temperature"` is always a
  number; your components must agree. Keep the agreement in one place, for example a `const` per
  key.

## Metadata, state or payload?

| | Metadata | Component state | Signal payload |
|--|----------|-----------------|----------------|
| Purpose | Tags and measurements about an entity | Data a component keeps | The data itself |
| Scope | Signal, group, component, port, cycle, mesh | One component | One signal |
| Value type | `string`, `bool` or a number | Any | Any |
| Lifetime | Travels with the entity | Across activations and runs; across processes with the [statestore plugin](Ready-made-plugins#statestore-keep-state-in-a-store) | Consumed in a cycle |
| Best for | Routing, filtering, weights, debugging | Counters, state machines | Business data |
