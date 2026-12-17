One component is rarely useful. The power of F-Mesh comes from connecting components with
**pipes**, so each one solves a small step of a bigger problem.

Pipes are simple:

- A pipe connects exactly one output port to exactly one input port.
- No pipe object is stored. `PipeTo` records the connection on both ports. `port.Pipe` only
  describes an edge to pass to `MultiPipe`.
- One-to-many and many-to-one connections are just several pipes.
- Pipes are untyped: any signal goes through any pipe.

## One to one

```mermaid
flowchart LR
    c1 -- "out → in" --> c2
```

<!-- snippet: pipes/one-to-one#pipe -->
```go
// Connect output "out" of c1 to input "in" of c2.
if err := c1.OutputByName("out").PipeTo(c2.InputByName("in")); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/dU9bnCkNoKQ) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/one-to-one/main.go)</sup>
<!-- /snippet -->

Signals put on `out` of `c1` move to `in` of `c2` when the cycle drains, and the output port is
cleared after the move:

<!-- snippet: pipes/one-to-one#body output -->
```go
c1, c2 := relay("c1"), relay("c2")
fm, err := fmesh.New("one-to-one")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(c1, c2); err != nil {
    log.Fatal(err)
}

// Connect output "out" of c1 to input "in" of c2.
if err := c1.OutputByName("out").PipeTo(c2.InputByName("in")); err != nil {
    log.Fatal(err)
}

_ = c1.InputByName("in").PutPayloads("hello")
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
fmt.Println(c2.OutputByName("out").Signals().FirstPayloadOrNil())
fmt.Println(c1.OutputByName("out").HasSignals()) // moved through the pipe, then cleared
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/dU9bnCkNoKQ) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/one-to-one/main.go)</sup>

<details>
<summary>Output</summary>

```text
hello
false
```

</details>
<!-- /snippet -->

## One to many (fan-out)

```mermaid
flowchart LR
    src --> a & b & c
```

Pass several destinations to `PipeTo`. Every signal on the output goes to every destination:

<!-- snippet: pipes/fan-out#pipe -->
```go
if err := src.OutputByName("out").PipeTo(
    a.InputByName("in"),
    b.InputByName("in"),
    c.InputByName("in"),
); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/4SO4cr4RzCL) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/fan-out/main.go)</sup>
<!-- /snippet -->

<!-- snippet: pipes/fan-out#body output -->
```go
src, a, b, c := relay("src"), relay("a"), relay("b"), relay("c")
fm, err := fmesh.New("fan-out")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(src, a, b, c); err != nil {
    log.Fatal(err)
}

if err := src.OutputByName("out").PipeTo(
    a.InputByName("in"),
    b.InputByName("in"),
    c.InputByName("in"),
); err != nil {
    log.Fatal(err)
}

// The wiring, from both ends:
fmt.Println(src.OutputByName("out").Pipes().Len(), a.InputByName("in").Pipes().First().ComponentName())

_ = src.InputByName("in").PutPayloads("news")
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
for _, dest := range []*component.Component{a, b, c} {
    fmt.Println(dest.Name(), dest.OutputByName("out").Signals().FirstPayloadOrNil())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/4SO4cr4RzCL) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/fan-out/main.go)</sup>

<details>
<summary>Output</summary>

```text
3 src
a news
b news
c news
```

</details>
<!-- /snippet -->

`out.Pipes()` returns the destinations of an output (a `*port.Group`), `in.Pipes()` the sources of
an input, and `HasPipes()` tells whether there is any. An output with no pipes keeps its signals:
nothing moves them.

> [!IMPORTANT]
> Signals are passed **by pointer**, not deep-copied. With fan-out, all destinations share the same
> `*signal.Signal`. Signals are copy-on-write, so `WithMeta`, `MapPayload` and friends never change
> the shared one. The payload is not copied: never mutate a payload you received (a map, a slice);
> build a new one.

## Many to one (fan-in)

```mermaid
flowchart LR
    charlie & alpha & bravo --> sink
```

Pipe several outputs to the same input:

<!-- snippet: pipes/fan-in#pipe -->
```go
// Several outputs piped to one input, wired in any order:
for _, c := range []*component.Component{charlie, alpha, bravo} {
    if err := c.OutputByName("out").PipeTo(sink.InputByName("in")); err != nil {
        log.Fatal(err)
    }
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/bMuD4KF0uZ6) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/fan-in/main.go)</sup>
<!-- /snippet -->

All signals appear on the one input port, in **upstream component-name order**, whatever order you
wired them in:

<!-- snippet: pipes/fan-in#body output -->
```go
sink, err := component.New("sink",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
    }),
)
if err != nil {
    log.Fatal(err)
}
charlie, alpha, bravo := source("charlie"), source("alpha"), source("bravo")

fm, err := fmesh.New("fan-in")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(charlie, alpha, bravo, sink); err != nil {
    log.Fatal(err)
}
// Several outputs piped to one input, wired in any order:
for _, c := range []*component.Component{charlie, alpha, bravo} {
    if err := c.OutputByName("out").PipeTo(sink.InputByName("in")); err != nil {
        log.Fatal(err)
    }
}
for _, c := range []*component.Component{charlie, alpha, bravo} {
    _ = c.InputByName("in").PutPayloads("go")
}
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
// Arrival order is upstream component-name order.
fmt.Println(slices.Collect(sink.OutputByName("out").Signals().Payloads()))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/bMuD4KF0uZ6) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/fan-in/main.go)</sup>

<details>
<summary>Output</summary>

```text
[from alpha from bravo from charlie]
```

</details>
<!-- /snippet -->

## Wiring many pipes at once

A bare error from `PipeTo` does not tell you which of many wiring lines failed. `port.MultiPipe`
takes a list of edges and names the one that failed. A nil port (`OutputByName` and `InputByName`
return `nil` for an unknown name) is an error, not a panic:

<!-- snippet: pipes/multipipe#body output -->
```go
c1, _ := component.New("c1", component.WithOutputs("o1"))
c2, _ := component.New("c2", component.WithInputs("i1"), component.WithOutputs("o1"))
c3, _ := component.New("c3", component.WithInputs("i1"))

err := port.MultiPipe(
    port.Pipe{From: c1.OutputByName("o1"), To: c2.InputByName("i1")},
    port.Pipe{From: c2.OutputByName("o1"), To: c3.InputByName("i1")},
)
fmt.Println(err)

// The failing edge is named; a typo in a port name is an error, not a panic.
err = port.MultiPipe(
    port.Pipe{From: c1.OutputByName("o1"), To: c3.InputByName("i1")},
    port.Pipe{From: c2.OutputByName("o1"), To: c3.InputByName("input")},
)
fmt.Println(err)

// A pipe goes from an output to an input.
err = port.MultiPipe(port.Pipe{From: c2.InputByName("i1"), To: c3.InputByName("i1")})
fmt.Println(err, errors.Is(err, port.ErrInvalidPipeDirection))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/unkP9HFrZ24) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/multipipe/main.go)</sup>

<details>
<summary>Output</summary>

```text
<nil>
cannot pipe: o1 -> <missing port>
piping i1 -> i1: pipe validation failed: pipe must go from output to input true
```

</details>
<!-- /snippet -->

To copy signals right away instead of registering a connection, see
[MultiForward](Ports#forwarding-several-pairs-at-once). To pipe by a naming convention instead of by
hand, see [autowire](Ready-made-plugins#autowire-pipes-by-naming-convention).

## Removing pipes

`Unpipe` is the reverse of `PipeTo`: it removes one pipe per destination named, from both ends.
`port.MultiUnpipe` is the reverse of `MultiPipe`. `UnpipeAll` and `port.MultiUnpipeAll` remove every
pipe of a pair, however many times it was piped:

<!-- snippet: pipes/unpipe#body output -->
```go
a, err := component.New("a", component.WithOutputs("out"))
if err != nil {
    log.Fatal(err)
}
b, err := component.New("b", component.WithInputs("in"))
if err != nil {
    log.Fatal(err)
}
out, in := a.OutputByName("out"), b.InputByName("in")

_ = out.PipeTo(in)
_ = out.PipeTo(in) // PipeTo does not deduplicate: two pipes
fmt.Println(out.Pipes().Len())

if err := out.Unpipe(in); err != nil { // removes one pipe, from both ends
    log.Fatal(err)
}
fmt.Println(out.Pipes().Len(), in.Pipes().Len())

if err := out.UnpipeAll(in); err != nil { // removes every pipe between the two
    log.Fatal(err)
}
fmt.Println(out.HasPipes())

err = out.Unpipe(in)
fmt.Println(errors.Is(err, port.ErrNotPiped))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/S7SoL9eAl_3) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/unpipe/main.go)</sup>

<details>
<summary>Output</summary>

```text
2
1 1
false
true
```

</details>
<!-- /snippet -->

- `PipeTo` does not check for an existing pipe: piping the same pair twice makes two pipes, and
  every signal arrives twice. See [Piping twice delivers twice](Caveats#piping-twice-delivers-twice).
- A destination with no pipe fails with `port.ErrNotPiped`, and then nothing is removed.
- `OnOutboundUnpipe` and `OnInboundUnpipe` hooks run once every pipe of the call is removed, once
  per pipe; they observe and cannot keep the pipe.
- Like every structure change, `PipeTo` and `Unpipe` fail with `fmesh.ErrStructureLocked` while the
  mesh runs: wire and unwire between runs.

## Loops

```mermaid
flowchart LR
    countdown -- "n → n" --> countdown
```

A component can pipe its output to its own input. This is fully supported and common: like
recursion, it lets a component activate itself again, in the next cycle. `LoopbackPipe` wires it by
port names:

<!-- snippet: pipes/loop#pipe -->
```go
// The same as countdown.OutputByName("n").PipeTo(countdown.InputByName("n")),
// with an error that names a missing port.
if err := countdown.LoopbackPipe("n", "n"); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/o50KHSCDUer) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/loop/main.go)</sup>
<!-- /snippet -->

The component decides how many cycles it runs: it stops by not writing to the loop.

<!-- snippet: pipes/loop#body output -->
```go
countdown, err := component.New("countdown",
    component.WithInputs("n"),
    component.WithOutputs("n"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        n, err := this.InputByName("n").Signals().FirstAs[int]()
        if err != nil {
            return err
        }
        fmt.Println(n)
        if n == 0 {
            return nil // no output: no next activation, the mesh stops
        }
        return this.OutputByName("n").PutPayloads(n - 1)
    }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("loop")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(countdown); err != nil {
    log.Fatal(err)
}

// The same as countdown.OutputByName("n").PipeTo(countdown.InputByName("n")),
// with an error that names a missing port.
if err := countdown.LoopbackPipe("n", "n"); err != nil {
    log.Fatal(err)
}

_ = countdown.InputByName("n").PutPayloads(3)
if _, err := fm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/o50KHSCDUer) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/pipes/loop/main.go)</sup>

<details>
<summary>Output</summary>

```text
3
2
1
0
```

</details>
<!-- /snippet -->

A loop that always emits runs until the cycle or time limit. More loop techniques (generators,
kick-start ports, heartbeats) are in [Patterns and recipes](Patterns-and-recipes#feedback-loops-and-generators).

## Routing without pipes

Inside an activation function you can choose where each signal goes: one output port per
destination, and `port.ForwardWithFilter` or a loop that picks the port. See
[Forwarding signals](Ports#forwarding-signals) and
[Content-based routing](Patterns-and-recipes#content-based-routing).

## What ports and pipes can build

| Pattern | Idea |
|---|---|
| **Fan-out** (broadcast, observer, pub-sub) | Send signals to many components |
| **Fan-in** (merge, aggregator) | Combine signals from many components |
| **Pipeline** | Pass signals through processing stages in order |
| **Load balancer** | Spread signals across several components |
| **Filter** | Pass or block signals by a condition |
| **State machine** | Change state based on incoming signals |
| **Circuit breaker** | Stop processing for a while after too many failures |
| **Rate limiter** | Limit how fast signals flow |
| **Batching** | Process signals in groups |

Worked examples: [Patterns and recipes](Patterns-and-recipes) and
[fmesh-examples](https://github.com/hovsep/fmesh-examples).
