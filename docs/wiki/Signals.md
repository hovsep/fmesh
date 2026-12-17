A **signal** is the unit of data that moves between components. It has two parts:

1. **Payload**: the data. Any Go value, `nil` included.
2. **Metadata**: optional entries (string, bool or number values) for routing, filtering and
   debugging. See [Metadata](Metadata).

Every signal has a payload. There is no "empty" signal: a `nil` payload is still a payload.

<!-- snippet: signals/new#body output -->
```go
sig := signal.New("example payload")
fmt.Println(sig.Payload())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/6VeMfGirvVM) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/new/main.go)</sup>

<details>
<summary>Output</summary>

```text
example payload
```

</details>
<!-- /snippet -->

Full API: [signal package](https://pkg.go.dev/github.com/hovsep/fmesh/signal).

## Immutability (copy-on-write)

Signals are **immutable**. `WithMeta`, `WithMetaMany`, `WithoutMeta` and `MapPayload` return a
**new** signal; the original never changes. This matters on fan-out: several ports hold the same
signal pointer, and immutability stops one component from changing what another one sees.

<!-- snippet: signals/cow#body output -->
```go
original := signal.New("hello")
tagged := original.WithMeta("source", "sensor1")

fmt.Println(original.Meta().Has("source")) // the original never changes
fmt.Println(tagged.Meta().Has("source"))

// Meta() returns a copy: changing it does not change the signal.
tagged.Meta().Set("source", "forged")
fmt.Println(tagged.Meta().ValueOrDefault("source", ""))

// So always assign the result of a change.
tagged = tagged.WithMeta("processed", true)
fmt.Println(tagged.Meta().Keys())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/HBg50frkMCH) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/cow/main.go)</sup>

<details>
<summary>Output</summary>

```text
false
true
sensor1
[processed source]
```

</details>
<!-- /snippet -->

> [!WARNING]
> The payload itself is not copied. If it is a pointer, slice or map, do not mutate it: other
> components may read it at the same time. See
> [Payloads are shared between destinations](Caveats#payloads-are-shared-between-destinations).

## Reading typed payloads

The payload is `any`, because one pipe can carry mixed types. To read it as a concrete type, use
one of two generic methods:

<!-- snippet: signals/typed#body output -->
```go
sig := signal.New(21.5)

// As returns an error on a wrong type. It never panics.
temperature, err := sig.As[float64]()
fmt.Println(temperature, err)

_, err = sig.As[int]()
fmt.Println(err)

// PayloadOrDefault returns the default on a wrong or missing type.
retries := signal.New("three").PayloadOrDefault(0)
fmt.Println(retries)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/iPxaRytbp5w) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/typed/main.go)</sup>

<details>
<summary>Output</summary>

```text
21.5 <nil>
signal payload is float64, not int
0
```

</details>
<!-- /snippet -->

Both are safe on a nil `*Signal`. A port's `Signals()` is a [group](#signal-groups), and its `First`
returns nil when it is empty, so reading from a port is one chain:

<!-- snippet: signals/port-read#body output -->
```go
p, err := port.NewInput("in")
if err != nil {
    log.Fatal(err)
}
if err := p.PutPayloads(7, 8, 9); err != nil {
    log.Fatal(err)
}

n, err := p.Signals().FirstAs[int]()      // signal.ErrNoSignalsInGroup when empty
m := p.Signals().FirstPayloadOrDefault(0) // the default when empty or of another type
fmt.Println(n, err, m)

_, err = signal.NewGroup().FirstAs[int]()
fmt.Println(err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/rsJSY1cjVCr) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/port-read/main.go)</sup>

<details>
<summary>Output</summary>

```text
7 <nil> 7
group has no signals
```

</details>
<!-- /snippet -->

`As` returns an error instead of panicking on purpose. A component cannot know that an upstream
component changed its payload type, and a panic would stop the whole mesh.

> [!WARNING]
> **Prefer `As`.** `PayloadOrDefault` cannot tell "wrong type" from "missing", and reports neither.
> If a producer changes from `int` to `int64`, everything downstream quietly gets `0`. Use
> `PayloadOrDefault` only when the default is the right answer for a wrong type.

<!-- snippet: signals/upstream-changed#body output -->
```go
// Upstream changed int -> int64:
sig := signal.New(int64(42))

price := sig.PayloadOrDefault(0) // 0, and nothing tells you why
fmt.Println(price)

_, err := sig.As[int]() // the error says what happened
fmt.Println(err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/7NVeZWk1Olc) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/upstream-changed/main.go)</sup>

<details>
<summary>Output</summary>

```text
0
signal payload is int64, not int
```

</details>
<!-- /snippet -->

`PayloadOrDefault` infers the type from the default, so there are no per-type helpers like
`AsInt`. That has one trap:

> [!IMPORTANT]
> An untyped `0` is an `int`. So `PayloadOrDefault(0)` on a **float64** payload returns `0`, not
> the payload. Pass `0.0`, or use `Float64OrDefault`, the one per-type shorthand, kept for this
> reason.

<!-- snippet: signals/float-trap#body output -->
```go
reading := signal.New(36.6)

fmt.Println(reading.PayloadOrDefault(0))   // an untyped 0 is an int: wrong type, default
fmt.Println(reading.PayloadOrDefault(0.0)) // a float64 default
fmt.Println(reading.Float64OrDefault(0))   // the one per-type shorthand
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/0MyUiaaDbfu) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/float-trap/main.go)</sup>

<details>
<summary>Output</summary>

```text
0
36.6
36.6
```

</details>
<!-- /snippet -->

Two more readers:

- `AsGroup()`: the payload as a `*signal.Group`, for a signal that carries other signals.
- `AsNumber()`: returns `(float64, bool)`, see below.

### AsNumber

`AsNumber` is the loose reader. It accepts `float64`, `float32`, `int`, `int64` and `uint64`. A
`bool` becomes `1` or `0`. Anything else returns `false`.

<!-- snippet: signals/as-number#body output -->
```go
for _, sig := range []*signal.Signal{
    signal.New(3),
    signal.New(float32(2.5)),
    signal.New(true),
    signal.New("air"),
} {
    value, ok := sig.AsNumber()
    fmt.Println(value, ok)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/NgPb1He0EVU) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/as-number/main.go)</sup>

<details>
<summary>Output</summary>

```text
3 true
2.5 true
1 true
0 false
```

</details>
<!-- /snippet -->

Use it when code must decide whether a signal is a number **at all**, for example a logger or a
visualizer that does not know which component produced the signal.

## Signal groups

A **signal group** is an ordered list of signals, each with a payload of any type. A port's signals
are a group.

<!-- snippet: signals/group#body output -->
```go
group := signal.NewGroup(1, nil, 3, []int{4, 5, 6}, map[byte]byte{7: 8})
fmt.Println(group.Len())

// A signal can carry a whole group:
batch := signal.New(signal.NewGroup("a", "b"))
inner, err := batch.AsGroup()
fmt.Println(inner.Len(), err)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/UYL_7miPaLY) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/group/main.go)</sup>

<details>
<summary>Output</summary>

```text
5
2 <nil>
```

</details>
<!-- /snippet -->

Groups are copy-on-write too. For the whole group API (filter, map, reduce, iterate), see
[Collections and groups](Collections-and-groups#groups).

## Metadata

**Metadata** describes a signal without changing its payload. Each value is a `string`, a `bool` or
a number. Use the `With*` methods and assign the result:

<!-- snippet: signals/meta#body output -->
```go
sig := signal.New("measurement").WithMetaMany(map[string]string{
    "priority": "high",
    "source":   "sensor1",
})

// Strings, bools and numbers share one store.
sig = sig.WithMeta("weight", 0.85)

// Read: the type comes from the comparison value or the default.
if sig.Meta().ValueIs("priority", "high") {
    fmt.Println("high priority")
}
fmt.Println(sig.Meta().ValueOrDefault("weight", 0.0))

// Remove: assign the result, as with every change to a signal.
sig = sig.WithoutMeta("source")
fmt.Println(sig.Meta().Keys())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/QRpIvk1YqIQ) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/meta/main.go)</sup>

<details>
<summary>Output</summary>

```text
high priority
0.85
[priority weight]
```

</details>
<!-- /snippet -->

| Method | Description |
|--------|-------------|
| `WithMeta(key, value)` | Add or update one entry (string, bool or number) |
| `WithMetaMany(map)` | Add or update many |
| `WithoutMeta(keys...)` | Remove entries |

Metadata travels with the signal through pipes. For the store API, see [Metadata](Metadata).

## Predicates

The `signal` package has composable predicates for `Filter`, `Find`, `Any`, `Every` and `Count`:

<!-- snippet: signals/predicates#body output -->
```go
signals := signal.NewGroup().
    With(signal.New("a").WithMeta("priority", "high").WithMeta("source", "sensor1")).
    With(signal.New("b").WithMeta("priority", "low").WithMeta("source", "sensor2")).
    With(signal.New("c").WithMeta("source", "gateway"))

urgent := signals.Filter(signal.And(
    signal.HasMeta("priority"),
    signal.MetaEquals("priority", "high"),
))
fromSensors := signals.Filter(signal.Or(
    signal.MetaEquals("source", "sensor1"),
    signal.MetaEquals("source", "sensor2"),
))
untagged := signals.Filter(signal.Not(signal.HasAnyMeta("priority")))
fmt.Println(urgent.Len(), fromSensors.Len(), untagged.Len())

fmt.Println(signals.Count(signal.MetaContains("source", "sensor")))
fmt.Println(signals.Any(signal.MetaEquals("priority", "low")))
fmt.Println(signals.Every(signal.HasMeta("source")))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/1oz1Rb60eZu) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/signals/predicates/main.go)</sup>

<details>
<summary>Output</summary>

```text
1 2 1
2
true
true
```

</details>
<!-- /snippet -->

| Helper | Matches when |
|--------|--------------|
| `HasMeta(keys...)` | all keys are present |
| `HasAnyMeta(keys...)` | at least one key is present |
| `MetaEquals(key, value)` | the key holds exactly this value, of the same type |
| `MetaContains(key, substr)` | the key holds a string that contains `substr` |
| `Not(p)`, `And(p1, p2)`, `Or(p1, p2)` | combine predicates |

## Function types

| Type | Signature | Used by |
|------|-----------|---------|
| `signal.Predicate` | `func(*Signal) bool` | `Filter`, `Find`, `Any`, `Every`, `Count`, `MapIf`, `MapPayloadsIf` |
| `signal.Mapper` | `func(*Signal) *Signal` | `Map`, `MapIf` |
| `signal.PayloadMapper` | `func(any) any` | `MapPayload`, `MapPayloads`, `MapPayloadsIf` |

## Errors

| Error | When |
|-------|------|
| `signal.ErrNoSignalsInGroup` | `FirstPayload()` or `FirstAs[T]()` on an empty group |

`Payload()` never fails. A nil payload is valid.
