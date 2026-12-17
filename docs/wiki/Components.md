A component is the building block of a mesh. Its behavior is one function, the **activation
function**.

- A component is not a long-running goroutine. F-Mesh calls its activation function when the
  component has input signals, and the function returns.
- Keep activation functions small and fast: read inputs, compute, write outputs. A function that
  never returns blocks the whole mesh.
- A component can keep **state** between activations. No locks are needed: a component activates
  at most once per cycle, on one goroutine.

Full API: [component package](https://pkg.go.dev/github.com/hovsep/fmesh/component).

## What a component has

| Element | Description |
|---|---|
| **Name** | Unique within one mesh. Used for lookup, logs and diagrams. |
| **Description** | Optional (`WithDescription`). Shown by exporters and tools. |
| **Inputs / outputs** | Any number of [ports](Ports). An activation does not have to use all of them. |
| **Activation function** | The logic. Runs when the component has input signals. |
| **State** | A key-value store that persists between activations and runs. |
| **Metadata** | String, bool and number entries. See [Metadata](Metadata). |
| **Hooks and plugins** | Code that runs around each activation. See [Hooks](Hooks), [Plugins](Plugins). |
| **Logger** | A standard library `*slog.Logger` whose records carry a `component` attribute. In a mesh it uses the mesh logger unless you set one with `WithLogger`. See [Logging](Configuration#logging). |
| **Mesh** | A component belongs to at most one mesh. `MeshName()` returns its name, or `""`. Adding it to a second mesh fails with `component.ErrAlreadyInMesh`. |

## The activation function

Every activation function has the same signature, `component.ActivationFunc`:

```text
func(ctx context.Context, this *component.Component) error
```

Through `this` you reach `Inputs()`, `Outputs()`, `InputByName()`, `OutputByName()`, `State()`,
`Meta()` and `Logger()`. A typical function reads its input signals, computes, and writes output
signals; written this way it behaves like a pure function. This one sums every number on its
input:

<!-- snippet: components/activation#func -->
```go
func sum(ctx context.Context, this *component.Component) error {
    total := 0
    for sig := range this.InputByName("in").Signals().All() {
        n, err := sig.As[int]() // an error, not a panic, for a payload of another type
        if err != nil {
            return err
        }
        total += n
    }
    return this.OutputByName("out").PutSignals(signal.New(total))
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/tJXAGA758X4) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/activation/main.go)</sup>
<!-- /snippet -->

`MaybeActivate` runs one activation without a mesh, which is handy for trying a component out and
for [unit tests](Testing):

<!-- snippet: components/activation#body output -->
```go
c, err := component.New("sum",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(sum),
)
if err != nil {
    log.Fatal(err)
}
if err := c.InputByName("in").PutPayloads(1, 2, 3); err != nil {
    log.Fatal(err)
}

result := c.MaybeActivate(context.Background()) // one activation, no mesh
fmt.Println(result.Code(), c.OutputByName("out").Signals().FirstPayloadOrNil())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/tJXAGA758X4) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/activation/main.go)</sup>

<details>
<summary>Output</summary>

```text
Success 6
```

</details>
<!-- /snippet -->

`sig.As[int]()` returns an error for a payload of another type instead of panicking like a bare type
assertion. See [Reading typed payloads](Signals#reading-typed-payloads). To return errors,
retry and recover from panics, see [Error handling](Error-handling).

## Composing activation functions

A component has one activation function, which often does several steps in a fixed order. The
`component` package has combinators that build one `ActivationFunc` from several:

<!-- snippet: components/sequential#body output -->
```go
c, err := component.New("adder",
    component.WithInputs("left", "right"),
    component.WithOutputs("sum"),
    component.WithActivationFunc(component.Sequential(
        component.RequireInputs("left", "right"), // waits, keeping what arrived
        logInputs,
        add,
    )),
)
if err != nil {
    log.Fatal(err)
}
ctx := context.Background()

_ = c.InputByName("left").PutPayloads(2)
fmt.Println(c.MaybeActivate(ctx).Code()) // "right" is empty: wait

_ = c.InputByName("right").PutPayloads(40)
fmt.Println(c.MaybeActivate(ctx).Code())
fmt.Println(c.OutputByName("sum").Signals().FirstPayloadOrNil())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/NRs9DKLuE0D) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/sequential/main.go)</sup>

<details>
<summary>Output</summary>

```text
Waiting for input (keep)
both inputs are there: 2 signals
Success
42
```

</details>
<!-- /snippet -->

`Sequential` runs the functions in order and stops at the first error, which becomes the
component's own error. So a step that returns `component.ErrWaitKeepingInputs` suspends the
component exactly as one big function would. What earlier steps wrote to output ports is still sent,
so put `RequireInputs` first.

### When or RequireInputs

Both check inputs. They behave differently:

| Combinator | Behavior | Use when |
|---|---|---|
| `component.When(pred, fn)` | Skips `fn` and returns `nil`. The component does nothing this cycle, and its inputs are cleared. | The component is **idle** until something arrives. |
| `component.RequireInputs(names...)` | Returns `ErrWaitKeepingInputs`. The component waits and **keeps** what already arrived. | The component **needs** every named input to compute. |

<!-- snippet: components/when-vs-require#body output -->
```go
// Idle: nothing on "trigger" means nothing to do.
idle := newComponent("idle", component.When(component.HasSignalsOn("trigger"), work))

// Needs both: keep what arrived and wait for the rest.
needy := newComponent("needy", component.Sequential(
    component.RequireInputs("trigger", "data"),
    work,
))

ctx := context.Background()
for _, c := range []*component.Component{idle, needy} {
    _ = c.InputByName("data").PutPayloads(1) // only "data" arrives
    r := c.MaybeActivate(ctx)
    fmt.Println(c.Name(), r.Code(), "keeps inputs:", r.KeepsInputs())
}

// An unknown port name fails the activation instead of waiting forever.
typo := newComponent("typo", component.RequireInputs("trigger", "dta"))
_ = typo.InputByName("trigger").PutPayloads(1)
fmt.Println(typo.MaybeActivate(ctx).Err())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/999kmjjpm1V) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/when-vs-require/main.go)</sup>

<details>
<summary>Output</summary>

```text
idle Success keeps inputs: false
needy Waiting for input (keep) keeps inputs: true
component returned an error: required input port "dta" does not exist
```

</details>
<!-- /snippet -->

> [!WARNING]
> `When` where you need `RequireInputs` silently drops signals: the cycle ends normally and the
> partial inputs are cleared.

`HasSignalsOn` returns `false` for a name the component has no port for. `RequireInputs` **fails**
the activation instead: waiting on a port that does not exist would wait forever.

### Pipeline

`Pipeline` covers a common shape: read inputs, transform the group, write one output.

<!-- snippet: components/pipeline#body output -->
```go
c, err := component.New("cleaner",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(component.Pipeline(
        []string{"in"}, // input ports, read in this order
        "out",          // one output port
        dropEmpty,      // stages, applied in order
        normalize,
    )),
)
if err != nil {
    log.Fatal(err)
}

_ = c.InputByName("in").PutPayloads("  Hello ", "", "WORLD")
c.MaybeActivate(context.Background())
fmt.Println(slices.Collect(c.OutputByName("out").Signals().Payloads()))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/Q1GVz3s69ej) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/pipeline/main.go)</sup>

<details>
<summary>Output</summary>

```text
[hello world]
```

</details>
<!-- /snippet -->

A stage is a `component.PipelineStage`, `func(signals *signal.Group) (*signal.Group, error)`:

- Inputs are read in the order the names are given.
- A failing stage is named in the error (`pipeline stage 1 failed: ...`).
- A stage that drops everything must return an **empty** group. Returning `nil` is an error.
- An unknown input or output port name fails the activation and names the port.

The stages of the example:

<!-- snippet: components/pipeline#decl -->
```go
func dropEmpty(signals *signal.Group) (*signal.Group, error) {
    return signals.Filter(func(s *signal.Signal) bool {
        return s.PayloadOrDefault("") != ""
    }), nil
}

func normalize(signals *signal.Group) (*signal.Group, error) {
    return signals.MapPayloads(func(p any) any {
        return strings.ToLower(strings.TrimSpace(p.(string)))
    }), nil
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/Q1GVz3s69ej) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/pipeline/main.go)</sup>
<!-- /snippet -->

Combinators compose a component's own behavior. Code **outside** the component, such as a plugin,
uses `BeforeActivation` / `AfterActivation` [hooks](Hooks) instead.

## State

Components are stateless by default. `State()` keeps data between activations, and between runs of
the same mesh. Set initial keys with `WithInitialState`:

<!-- snippet: components/state#body output -->
```go
counter, err := component.New("counter",
    component.WithDescription("counts every signal it sees and passes them on"),
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithInitialState(func(state component.State) {
        state.Set("count", 0)
    }),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        count, err := this.State().GetTyped[int]("count")
        if err != nil {
            return err
        }
        count += this.InputByName("in").Signals().Len()
        this.State().Set("count", count)

        return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
    }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("counting")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(counter); err != nil {
    log.Fatal(err)
}

// State survives between runs of the same mesh.
for _, batch := range [][]any{{"a", "b"}, {"c"}} {
    if err := counter.InputByName("in").PutPayloads(batch...); err != nil {
        log.Fatal(err)
    }
    if _, err := fm.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
    fmt.Println("count:", counter.State().Get("count"))
}

counter.ResetState()
fmt.Println("after reset:", counter.State().Has("count"))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/af7cexgy7mJ) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/state/main.go)</sup>

<details>
<summary>Output</summary>

```text
count: 2
count: 3
after reset: false
```

</details>
<!-- /snippet -->

### State API

`component.State` is a key-value store (string keys, `any` values):

<!-- snippet: components/state-api#body output -->
```go
c, err := component.New("c")
if err != nil {
    log.Fatal(err)
}
s := c.State()

s.Set("hits", 1)
fmt.Println(s.Has("hits"), s.Get("hits"), s.Get("missing"), s.GetOrDefault("missing", "n/a"))

_, err = s.GetTyped[string]("hits")
fmt.Println(err)

fmt.Println(s.SetIfAbsent("hits", 100), s.SetIfAbsent("misses", 0))

s.Upsert("hits", func(old any) any { return old.(int) + 1 })  // old is nil if missing
fmt.Println(s.Update("nope", func(old any) any { return 1 })) // only if the key exists
fmt.Println(s.UpdateAndGet("hits", func(old any) any { return old.(int) * 10 }))

s.Delete("misses")
fmt.Println(s.All()) // a copy
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/eJLwpvqgAAf) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/state-api/main.go)</sup>

<details>
<summary>Output</summary>

```text
true 1 <nil> n/a
state key "hits" is int, not string
false true
false
20
map[hits:20]
```

</details>
<!-- /snippet -->

| Method | Description |
|--------|-------------|
| `Has(key)` | True if the key exists |
| `Get(key)` | Value, or `nil` |
| `GetOrDefault(key, default)` | Value, or the default |
| `GetTyped[T](key)` | Value as `T`; an error if the key is missing or has another type |
| `Set(key, value)` | Sets a value |
| `SetIfAbsent(key, value)` | Sets only if the key is missing; returns whether it did |
| `Delete(key)` | Removes a key |
| `All()` | A copy of every key and value |
| `Upsert(key, fn)` | Stores `fn(current)`; `current` is `nil` if missing |
| `Update(key, fn)` | Like `Upsert`, only if the key exists; returns whether it did |
| `UpdateAndGet(key, fn)` | Like `Upsert`, and returns the stored value |

`ResetState()` wipes the state.

### Keeping state in a store

`State` is an in-memory map: it lives across activations and runs, and dies with the process. To
keep it in a store, so a component picks up where it stopped in a new mesh or a new process, use the
[statestore plugin](Ready-made-plugins#statestore-keep-state-in-a-store), or
[statestore-files](Ready-made-plugins#statestore-files-state-in-files) for files on disk.

## Indexed ports

Create many ports with a prefix and an index range, at construction or later:

<!-- snippet: components/indexed#body output -->
```go
c, err := component.New("worker",
    component.WithIndexedInputs("in", 0, 3), // in0, in1, in2, in3
    component.WithIndexedOutputs("out", 1, 2),
)
if err != nil {
    log.Fatal(err)
}
if err := c.AddIndexedInputs("extra", 1, 2); err != nil {
    log.Fatal(err)
}

for p := range c.Inputs().All() {
    fmt.Print(p.Name(), " ")
}
fmt.Println()

err = c.AddIndexedOutputs("bad", 3, 1)
fmt.Println(errors.Is(err, port.ErrInvalidRangeForIndexedGroup))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/cOSmsAQTmBv) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/indexed/main.go)</sup>

<details>
<summary>Output</summary>

```text
extra1 extra2 in0 in1 in2 in3 
true
```

</details>
<!-- /snippet -->

Both forms take [port options](Ports#one-port-with-options) after the range, and every port gets the
same ones. `RemoveIndexedInputs` / `RemoveIndexedOutputs` take the same prefix and range.

## Waiting for inputs

A component activates when **any** of its inputs has signals. Sometimes it must not compute until
signals are on several ports. Return a wait sentinel from the activation function to make it wait.

Take two chains of different length that meet in `sum`:

```mermaid
flowchart LR
    d1 --> d2 --> d3 -- left --> sum
    d4 --> d5 -- right --> sum
```

The right chain is shorter, so its signal reaches `sum` one cycle before the left one. `sum` waits
until both ports have signals, keeping the one that arrived:

<!-- snippet: components/waiting#sum -->
```go
sum, err := component.New("sum",
    component.WithInputs("left", "right"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        if !this.Inputs().AllHaveSignals() {
            return component.ErrWaitKeepingInputs // wait, keeping what already arrived
        }
        a := this.InputByName("left").Signals().FirstPayloadOrDefault(0)
        b := this.InputByName("right").Signals().FirstPayloadOrDefault(0)
        return this.OutputByName("out").PutPayloads(a + b)
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/HzLtgI6VZIE) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/waiting/main.go)</sup>
<!-- /snippet -->

Both chains start in the same cycle:

<!-- snippet: components/waiting#seed -->
```go
// Start both chains in the same cycle.
_ = d1.InputByName("in").PutPayloads(1)
_ = d4.InputByName("in").PutPayloads(10)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/HzLtgI6VZIE) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/waiting/main.go)</sup>
<!-- /snippet -->

The run, cycle by cycle (`d1..d5` add one to what they receive):

<!-- snippet: components/waiting#body output -->
```go
sum, err := component.New("sum",
    component.WithInputs("left", "right"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        if !this.Inputs().AllHaveSignals() {
            return component.ErrWaitKeepingInputs // wait, keeping what already arrived
        }
        a := this.InputByName("left").Signals().FirstPayloadOrDefault(0)
        b := this.InputByName("right").Signals().FirstPayloadOrDefault(0)
        return this.OutputByName("out").PutPayloads(a + b)
    }),
)
if err != nil {
    log.Fatal(err)
}
d1, d2, d3, d4, d5 := inc("d1"), inc("d2"), inc("d3"), inc("d4"), inc("d5")

fm, err := fmesh.New("join", fmesh.WithHooks(printCycles))
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(d1, d2, d3, d4, d5, sum); err != nil {
    log.Fatal(err)
}
if err := port.MultiPipe(
    port.Pipe{From: d1.OutputByName("out"), To: d2.InputByName("in")},
    port.Pipe{From: d2.OutputByName("out"), To: d3.InputByName("in")},
    port.Pipe{From: d3.OutputByName("out"), To: sum.InputByName("left")},
    port.Pipe{From: d4.OutputByName("out"), To: d5.InputByName("in")},
    port.Pipe{From: d5.OutputByName("out"), To: sum.InputByName("right")},
); err != nil {
    log.Fatal(err)
}

// Start both chains in the same cycle.
_ = d1.InputByName("in").PutPayloads(1)
_ = d4.InputByName("in").PutPayloads(10)

if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
fmt.Println("sum:", sum.OutputByName("out").Signals().FirstPayloadOrNil())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/HzLtgI6VZIE) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/waiting/main.go)</sup>

<details>
<summary>Output</summary>

```text
cycle 1: d1(Success) d4(Success)
cycle 2: d2(Success) d5(Success)
cycle 3: d3(Success) sum(Waiting for input (keep))
cycle 4: sum(Success)
cycle 5: nothing activated
sum: 16
```

</details>
<!-- /snippet -->

Two sentinel errors control waiting:

| Error | Behavior | Use when |
|-------|----------|----------|
| `component.ErrWaitKeepingInputs` | Wait and **keep** the input signals for the next cycle | Every signal matters, for example a join waiting for its second operand |
| `component.ErrWaitDroppingInputs` | Wait and **drop** the signals received this cycle | A partial input is useless without the rest |

<!-- snippet: components/wait-modes#body output -->
```go
ctx := context.Background()
for _, c := range []*component.Component{
    newJoin("keeping", component.ErrWaitKeepingInputs),
    newJoin("dropping", component.ErrWaitDroppingInputs),
} {
    _ = c.InputByName("a").PutPayloads(1)
    r := c.MaybeActivate(ctx)
    fmt.Println(c.Name(), r.IsWaiting(), r.KeepsInputs(), errors.Is(r.Err(), component.ErrWaitingForInputs))
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/qQ4kISqMF8N) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/wait-modes/main.go)</sup>

<details>
<summary>Output</summary>

```text
keeping true true true
dropping true false true
```

</details>
<!-- /snippet -->

- Choose the mode on purpose. The wrong one loses data or stalls.
- `errors.Is(err, component.ErrWaitingForInputs)` matches both. Returning plain
  `ErrWaitingForInputs` drops the inputs, like `ErrWaitDroppingInputs`.
- Waiting does not hold back outputs. Whatever the activation wrote before it returned a wait
  sentinel is sent downstream in that cycle, so a component can report progress while it waits. To
  send nothing until the inputs are complete, decide first, then write. See
  [Outputs written before a wait are sent](Caveats#outputs-written-before-a-wait-are-sent).
- Only waiting keeps inputs. A returned error, a panic or a hook failure clears the inputs like a
  success does, so under a tolerant error strategy a partial input is lost.
- Only `ErrWaitKeepingInputs` can stall a mesh forever, and
  [livelock detection](Running-a-mesh#livelock-detection) stops such a run. A waiter that writes to
  a connected port on every wait never stalls but never stops either: the run ends at the cycle or
  time limit.

The same check as a combinator, which also fails on a port name that does not exist, is
`component.Sequential(component.RequireInputs("left", "right"), sum)`: see
[Composing activation functions](#composing-activation-functions).

## Nested meshes

There is no special "sub-mesh" type. A component can **run another mesh inside its activation
function** and treat it as a black box. Build the inner mesh separately (do not add its components
to the outer mesh) and call its `Run`:

<!-- snippet: components/nested#body output -->
```go
inner := factorize() // built once, run on every activation

factorizer, err := component.New("factorizer",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        for sig := range this.InputByName("in").Signals().All() {
            // Outer signal -> inner mesh input
            if err := inner.ComponentByName("step").InputByName("n").PutSignals(sig); err != nil {
                return err
            }
            var factors []any
            // Collect what the inner mesh produces, cycle by cycle.
            if _, err := inner.Run(ctx); err != nil {
                return fmt.Errorf("inner mesh failed: %w", err)
            }
            factors = slices.Collect(inner.ComponentByName("step").OutputByName("factor").Signals().Payloads())
            // Inner mesh output -> outer signal
            if err := this.OutputByName("out").PutPayloads(fmt.Sprint(sig.Payload(), " = ", factors)); err != nil {
                return err
            }
        }
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}

_ = factorizer.InputByName("in").PutPayloads(12, 97)
factorizer.MaybeActivate(context.Background())
for s := range factorizer.OutputByName("out").Signals().All() {
    fmt.Println(s.Payload())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/Nez-EVSIbOj) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/nested/main.go)</sup>

<details>
<summary>Output</summary>

```text
12 = [2 2 3]
97 = [97]
```

</details>
<!-- /snippet -->

The inner mesh here is one component that loops back to itself:

<!-- snippet: components/nested#decl -->
```go
// factorize builds the inner mesh: one component that splits off prime factors,
// looping back to itself until the number is 1.
func factorize() *fmesh.FMesh {
    inner, err := fmesh.New("factorize")
    if err != nil {
        log.Fatal(err)
    }
    step, err := component.New("step",
        component.WithInputs("n"),
        component.WithOutputs("n", "factor"),
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            n, err := this.InputByName("n").Signals().FirstAs[int]()
            if err != nil || n < 2 {
                return err // done: stay silent, the inner mesh stops
            }
            f := 2
            for n%f != 0 {
                f++
            }
            if err := this.OutputByName("factor").PutPayloads(f); err != nil {
                return err
            }
            return this.OutputByName("n").PutPayloads(n / f)
        }),
    )
    if err != nil {
        log.Fatal(err)
    }
    if err := inner.AddComponents(step); err != nil {
        log.Fatal(err)
    }
    if err := step.LoopbackPipe("n", "n"); err != nil {
        log.Fatal(err)
    }
    return inner
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/Nez-EVSIbOj) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/nested/main.go)</sup>
<!-- /snippet -->

- **Blocking**: `inner.Run(ctx)` blocks until the inner mesh stops.
- **Separate**: the outer scheduler does not see inner components. Pipes work only inside one mesh.
- **Manual bridging**: you copy signals in and out yourself. `port.MultiForward` helps with many
  ports; see [Forwarding several pairs at once](Ports#forwarding-several-pairs-at-once).
- **Recursive**: an inner component can wrap another mesh, to any depth.
- **Reuse**: build the inner mesh once and run it many times; its component state persists. One
  `Run` must finish before the next starts.

## Clearing and flushing ports by hand

The scheduler clears inputs and flushes outputs after each cycle. These methods do the same on
demand, for example in a hook, a test, or before a rerun:

| Method | What it does |
|--------|--------------|
| `c.ClearInputs(ctx)` | Removes every signal from every input port (fires `OnClear` hooks) |
| `c.ClearOutputs(ctx)` | Removes every signal from every output port |
| `c.FlushOutputs(ctx)` | Sends every output port's signals through its pipes, then clears the port. A port with no pipes is left as is |

<!-- snippet: components/clear-by-hand#body output -->
```go
c, err := component.New("parser",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return errors.New("bad input")
    }),
    component.WithHooks(func(h *component.Hooks) {
        // Make a failure final: drop the inputs, so a rerun does not replay them.
        h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
            if ac.Result.IsError() {
                return ac.Component.ClearInputs(ctx)
            }
            return nil
        })
    }),
)
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("in").PutPayloads("garbage")
fmt.Println(c.MaybeActivate(context.Background()).Err())
fmt.Println("inputs left:", c.Inputs().SignalsCount())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/VbIYfCv142u) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/components/clear-by-hand/main.go)</sup>

<details>
<summary>Output</summary>

```text
component returned an error: bad input
inputs left: 0
```

</details>
<!-- /snippet -->

## Hooks on a component

| Hook | Runs |
|---|---|
| `OnCreation` | At the end of `component.New`, after all options and plugins |
| `BeforeActivation` | Before the activation function |
| `AfterActivation` | Once after every activation, whatever the outcome |

Register them with `component.WithHooks` at construction or `c.SetupHooks` later. A hook that fails
marks the activation `ActivationCodeFailed`; a hook that panics, `ActivationCodePanicked`. All the
details and examples: [Hooks](Hooks#component-hooks).
