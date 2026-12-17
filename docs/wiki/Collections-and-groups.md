F-Mesh has two ways to hold many entities:

- **Collection**: indexed by unique name. Holds components and ports.
- **Group**: an ordered list. Holds signals, ports (a port's pipes, a selection), components (a
  selection) and cycles.

Both share one read surface: `Len`, `IsEmpty`, `All`, `First`, `Find`, `Any`, `Every`, `Count`,
`Filter`. What you learn on one type works on the others.

One rule covers this whole page: **`signal.Group` is copy-on-write; everything else mutates in
place.** `With*` / `Without*` on `signal.Group` return a new group; `Add` / `Remove` /
`Meta().Set(...)` on the other types change the receiver.

## Iterating

Every collection and group has `All()`, which returns an `iter.Seq`. Range over it:

<!-- snippet: collections/iterate#body output -->
```go
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
for _, name := range []string{"charlie", "alpha", "bravo"} {
    c, err := component.New(name, component.WithInputs("in"), component.WithActivationFunc(noop))
    if err != nil {
        log.Fatal(err)
    }
    if err := fm.AddComponents(c); err != nil {
        log.Fatal(err)
    }
}

for c := range fm.Components().All() { // name order
    fmt.Println(c.Name())
}

in := fm.ComponentByName("alpha").InputByName("in")
if err := in.PutPayloads("first", "second"); err != nil {
    log.Fatal(err)
}
for s := range in.Signals().All() { // insertion order
    fmt.Println(s.Payload())
}

// For a slice, collect it.
fmt.Println(slices.Collect(in.Signals().Payloads()))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/d8O00LzDc1a) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/iterate/main.go)</sup>

<details>
<summary>Output</summary>

```text
alpha
bravo
charlie
first
second
[first second]
```

</details>
<!-- /snippet -->

- `break`, `continue` and `return` work as in any loop. To stop on an error, return it.
- `All()` allocates nothing. For a slice, collect it with `slices.Collect`.
- On a collection, the loop body may add or remove entities: the walk keeps the list it started
  with.

## Collections

| Type | Holds | Where |
|------|-------|-------|
| `component.Collection` | components, by name | `fm.Components()` |
| `port.Collection` | ports, by name | `c.Inputs()`, `c.Outputs()` |

- **Named access**: `ByName` returns the entity, or `nil`.
- **Unique names**: adding a duplicate name is an error.
- **Name order**: every traversal (`All`, `Filter`, `Find`, ...) goes in name order, the same on
  every run.

### Read and query

<!-- snippet: collections/query#body output -->
```go
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
for _, spec := range []struct{ name, status string }{
    {"api", "active"}, {"cache", "idle"}, {"db", "active"},
} {
    c, err := component.New(spec.name,
        component.WithInputs("in1", "in2", "in3"),
        component.WithMeta("status", spec.status),
        component.WithActivationFunc(noop))
    if err != nil {
        log.Fatal(err)
    }
    if err := fm.AddComponents(c); err != nil {
        log.Fatal(err)
    }
}

// Read
db := fm.Components().ByName("db")                           // nil if not found
fmt.Println(db.Inputs().ByName("in1").Name())                // nil if not found
fmt.Println(db.Inputs().ByNames("in1", "in3", "typo").Len()) // unknown names are skipped
fmt.Println(fm.Components().First().Name(), fm.Components().Len(), fm.Components().IsEmpty())

// Query
isActive := func(c *component.Component) bool {
    return c.Meta().ValueIs("status", "active")
}
active := fm.Components().Filter(isActive) // a component.Group, in name order
fmt.Println(active.Len())
fmt.Println(fm.Components().Find(isActive).Name()) // first match in name order, or nil
fmt.Println(fm.Components().Any(isActive), fm.Components().Every(isActive), fm.Components().Count(isActive))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/gsyYauwMMeE) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/query/main.go)</sup>

<details>
<summary>Output</summary>

```text
in1
2
api 3 false
2
api
true false 2
```

</details>
<!-- /snippet -->

`ByNames` and `Filter` return a read-only group (`port.Group`, `component.Group`): a snapshot that
never changes which component or mesh an item belongs to. To keep a list of your own, use a plain
slice.

> [!WARNING]
> `ByNames` silently skips names that match nothing, and `AllHaveSignals()` on an empty selection
> is `true`. So a typo in a port name reads as "ready". `component.RequireInputs` checks every name
> and reports the one it cannot find.

### Add and remove

A collection belongs to its component or mesh and owns its items: `Add` attaches an item and
refuses one another collection holds; `Remove` unpipes the item and detaches it. To change a mesh's
components or a component's ports, use the methods of the owner:

<!-- snippet: collections/add-remove#body output -->
```go
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
var cs []*component.Component
for _, name := range []string{"old", "deprecated", "current"} {
    c, err := component.New(name, component.WithActivationFunc(noop))
    if err != nil {
        log.Fatal(err)
    }
    cs = append(cs, c)
}

if err := fm.AddComponents(cs...); err != nil { // add in bulk: one call
    log.Fatal(err)
}
err = fm.AddComponents(cs[2]) // names are unique: an error
fmt.Println(err)

if err := fm.RemoveComponents("old", "deprecated"); err != nil {
    log.Fatal(err)
}
fmt.Println(fm.Components().Len(), cs[0].MeshName() == "")
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/nuWCAwAUNpZ) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/add-remove/main.go)</sup>

<details>
<summary>Output</summary>

```text
failed to add components to mesh: component "current" already exists
1 true
```

</details>
<!-- /snippet -->

`fm.AddComponents` / `RemoveComponents` and `c.AddInputs` / `RemoveInputs` and friends do more than
`fm.Components().Add`: they validate, hand over the mesh logger and fire the
`OnComponentAdded` / `OnComponentRemoved` hooks. Every structure change fails with
`fmesh.ErrStructureLocked` while the mesh runs; see
[The structure is frozen while the mesh runs](Caveats#the-structure-is-frozen-while-the-mesh-runs).

### port.Collection extras

<!-- snippet: collections/port-extras#body output -->
```go
c, err := component.New("joiner",
    component.WithInputs("a", "b", "c"),
    component.WithActivationFunc(noop))
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("b").PutPayloads(2, 3)
_ = c.InputByName("a").PutPayloads(1)

fmt.Println(c.Inputs().AllHaveSignals(), c.Inputs().AnyHasSignals())
fmt.Println(c.Inputs().SignalsCount())                       // signals across all ports
fmt.Println(slices.Collect(c.Inputs().Signals().Payloads())) // in port-name order
fmt.Println(c.Inputs().ByNames("a", "b").AllHaveSignals())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/W8myDNbp1q_-) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/port-extras/main.go)</sup>

<details>
<summary>Output</summary>

```text
false true
3
[1 2 3]
true
```

</details>
<!-- /snippet -->

Indexed ports (`in0` .. `in3`) are created with `component.WithIndexedInputs`; see
[Indexed ports](Components#indexed-ports).

## Groups

| Type | Mutability | Holds |
|------|------------|-------|
| `signal.Group` | **copy-on-write** | signals: a port's buffer, a batch in flight |
| `port.Group` | read-only | ports: a port's pipes (`p.Pipes()`), or a selection (`ByNames`, `Filter`) |
| `component.Group` | read-only | components: a selection (`fm.Components().Filter`) |
| `cycle.Group` | mutates in place | the cycle history (`RuntimeInfo.Cycles`) |

Groups keep insertion order (first in, first out) and allow duplicates. `signal.Group` is
copy-on-write because signals are shared by pointer across pipes: a change must not leak into
another component's view.

### Read

<!-- snippet: collections/group-read#body output -->
```go
g := signal.NewGroup().
    With(signal.New("low").WithMeta("priority", "low")).
    With(signal.New("urgent").WithMeta("priority", "high")).
    With(signal.New("later"))

fmt.Println(g.First().Payload(), g.Last().Payload())
fmt.Println(g.Find(signal.MetaEquals("priority", "high")).Payload())
fmt.Println(g.Find(signal.HasMeta("missing")) == nil) // nil if none
fmt.Println(g.Len(), g.IsEmpty(), signal.NewGroup().First() == nil)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/vv-1oXZMVtg) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/group-read/main.go)</sup>

<details>
<summary>Output</summary>

```text
low later
urgent
true
3 false true
```

</details>
<!-- /snippet -->

`cycle.Group` adds `ByNumber(n)`, which finds a cycle by number even after the
[history limit](Inspecting-a-run#runtimeinfo) dropped older ones.

### Build

<!-- snippet: collections/group-build#body output -->
```go
group := signal.NewGroup(1, "hello", 3.14, true)

// Copy-on-write: assign the result.
group = group.With(signal.New(42), nil) // nil signals are skipped
group = group.WithPayloads(5, 6, 7)
group = group.Join(signal.NewGroup("x", "y"))

fmt.Println(slices.Collect(group.Payloads()))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/VR8jCzzdeVU) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/group-build/main.go)</sup>

<details>
<summary>Output</summary>

```text
[1 hello 3.14 true 42 5 6 7 x y]
```

</details>
<!-- /snippet -->

Building a group one `With` at a time is cheap: an append does not copy the group. When the group
you append to is the newest one built from its storage, the new signals go into spare room after it;
older groups never see them, because each group reads only up to its own length. Appending twice to
the same group copies for the second append. So a loop of `g = g.With(s)`, or of
`out.PutPayloads(x)` in an activation, stays linear.

### Query

<!-- snippet: collections/group-query#body output -->
```go
g := signal.NewGroup().
    With(signal.New(1).WithMeta("priority", "high").WithMeta("processed", true)).
    With(signal.New(42).WithMeta("retry", true).WithMeta("processed", true)).
    With(signal.New([]int{4, 5}).WithMeta("processed", true))

high := g.Filter(signal.MetaEquals("priority", "high")) // a new group
fmt.Println(high.Len())
fmt.Println(g.Any(signal.HasMeta("urgent")), g.Every(signal.HasMeta("processed")), g.Count(signal.HasMeta("retry")))

fmt.Println(g.ContainsPayload(42))              // any comparable value
fmt.Println(g.Any(func(s *signal.Signal) bool { // slices, maps: write the predicate
    xs, err := s.As[[]int]()
    return err == nil && slices.Contains(xs, 5)
}))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/8B3ynVSFbZ7) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/group-query/main.go)</sup>

<details>
<summary>Output</summary>

```text
1
false true 1
true
true
```

</details>
<!-- /snippet -->

### Transform

All of these return a new group. Each signal keeps its metadata (with `Map`, unless your mapper
replaces it). The group's own metadata is not carried over: the result starts with an empty store.

<!-- snippet: collections/group-transform#body output -->
```go
g := signal.NewGroup(1, "two", 3)

isInt := func(s *signal.Signal) bool { _, err := s.As[int](); return err == nil }
double := func(p any) any { return p.(int) * 2 }

doubled := g.MapPayloadsIf(isInt, double)         // only ints; others kept as they are
doubledAll := g.Filter(isInt).MapPayloads(double) // every payload of a filtered group
fmt.Println(slices.Collect(doubled.Payloads()), slices.Collect(doubledAll.Payloads()))

// Whole-signal mappers; a nil result is dropped.
tagged := g.Map(func(s *signal.Signal) *signal.Signal {
    return s.WithMeta("seen", true)
})
onlyInts := g.MapIf(isInt, func(s *signal.Signal) *signal.Signal {
    return s.WithMeta("kind", "int")
})
fmt.Println(tagged.Every(signal.HasMeta("seen")), onlyInts.Count(signal.HasMeta("kind")))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/IPbaIHux3JY) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/group-transform/main.go)</sup>

<details>
<summary>Output</summary>

```text
[2 two 6] [2 6]
true 2
```

</details>
<!-- /snippet -->

`Map` and friends exist on `signal.Group` only. The other containers hold live entities: change
them in a loop over `All()`, and use `Filter` for a subset.

### Reduce

<!-- snippet: collections/group-reduce#body output -->
```go
g := signal.NewGroup(4, 8, 15, 16, 23, 42)

// Fold payloads into a typed accumulator.
sum := g.ReducePayloads(0, func(acc int, p any) int {
    n, _ := p.(int)
    return acc + n
})
fmt.Println(sum)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/LWi0qDx-IrI) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/group-reduce/main.go)</sup>

<details>
<summary>Output</summary>

```text
108
```

</details>
<!-- /snippet -->

### Payloads

<!-- snippet: collections/group-payloads#body output -->
```go
g := signal.NewGroup(10, 20)

for p := range g.Payloads() { // an iterator, like All()
    fmt.Println(p)
}

payload, err := g.FirstPayload() // signal.ErrNoSignalsInGroup if empty
fmt.Println(payload, err, g.FirstPayloadOrNil())

// Typed: an error or the default on an empty group or a wrong type
n, err := g.FirstAs[int]()
fmt.Println(n, err, g.FirstPayloadOrDefault(0))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/eyx8NPSWNwu) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/group-payloads/main.go)</sup>

<details>
<summary>Output</summary>

```text
10
20
10 <nil> 10
10 <nil> 10
```

</details>
<!-- /snippet -->

See [Reading typed payloads](Signals#reading-typed-payloads) for when to use which.

## Metadata on groups and collections

| Level | What it touches | Methods | Where |
|-------|-----------------|---------|-------|
| Own store | The group or collection itself | `WithMeta` on `signal.Group`; `Meta().Set(...)` elsewhere | everywhere |
| Contents | Each signal inside | `WithMetaOnEach`, `WithoutMetaOnEach` | `signal.Group` only |

`signal.Group.Meta()` returns a **copy**:

<!-- snippet: collections/group-meta#body output -->
```go
g := signal.NewGroup("a")

g.Meta().Set("k", "v") // changes a copy; g is unchanged
fmt.Println(g.Meta().Has("k"))

g = g.WithMeta("k", "v") // correct
fmt.Println(g.Meta().Has("k"))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/5m_nyOxz_Hy) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/collections/group-meta/main.go)</sup>

<details>
<summary>Output</summary>

```text
false
true
```

</details>
<!-- /snippet -->

On the mutating types, `Meta()` is the live store. `Filter` results start with empty metadata on
every type. See [Metadata](Metadata#groups-and-collections).

## Determinism

[Run determinism](Running-a-mesh#ordering-guarantees) comes from here:

1. **Within one port**, signals keep insertion order.
2. **Across ports and components**, every collection traversal goes in name order.

With deterministic activation functions, the same input gives the same output on every run.

## Same methods everywhere

| | Collection | Group |
|--|------------|-------|
| Iterate | `All()` (name order) | `All()` (insertion order) |
| Access | `ByName`, `ByNames`, `First` | `First`, `Last` (and `ByNumber` on `cycle.Group`) |
| Query | `Filter`, `Find`, `Any`, `Every`, `Count` | `Filter`, `Find`, `Any`, `Every`, `Count` |
| Names unique | yes | no |
| Lookups that find nothing | return `nil` | return `nil` |
