Let's build a first mesh. It computes the **min**, **max** and **sum** of a list of numbers. The
three calculations run **concurrently**, and a reporter combines their results:

```mermaid
flowchart LR
    source -- fan-out --> min & max & sum
    min -- "min" --> report
    max -- "max" --> report
    sum -- "sum" --> report
```

This small mesh already shows three things F-Mesh does for you:

- **fan-out**: one output feeds many components;
- **concurrency without goroutines**: components that are ready in the same cycle run in parallel;
- **fan-in with automatic sync**: the reporter runs once, when all three results are in.

The whole program is at the end of the page, with a button that runs it.

## Install

```bash
go get github.com/hovsep/fmesh
```

## Create a mesh

A mesh has a name:

<!-- snippet: getting-started/stats#mesh -->
```go
fm, err := fmesh.New("stats")
if err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

`New` also takes options, such as `fmesh.WithCyclesLimit`, `fmesh.WithTimeLimit` and
`fmesh.WithErrorHandlingStrategy`. The defaults are fine here; [Configuration](Configuration)
lists them all.

## Create the workers

A component does its work in an **activation function**. This helper builds a worker that reads
every number on its input port and reduces them to one result:

<!-- snippet: getting-started/stats#worker -->
```go
// worker reads every number on "in" and reduces them to one result on "out".
worker := func(name string, reduce func([]int) int) *component.Component {
    c, err := component.New(name,
        component.WithInputs("in"),
        component.WithOutputs("out"),
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            var nums []int
            for s := range this.InputByName("in").Signals().All() {
                n, err := s.As[int]() // a non-int payload is an error, not a panic
                if err != nil {
                    return err
                }
                nums = append(nums, n)
            }
            return this.OutputByName("out").PutSignals(signal.New(reduce(nums)))
        }),
    )
    if err != nil {
        log.Fatal(err)
    }
    return c
}

minC := worker("min", slices.Min[[]int])
maxC := worker("max", slices.Max[[]int])
sumC := worker("sum", func(nums []int) int {
    total := 0
    for _, n := range nums {
        total += n
    }
    return total
})
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

The activation function **reads inputs, writes outputs and returns**:

- When a component activates, its input signals are already on its ports. You read them; you
  never wait for them.
- Writing is non-blocking. You _put_ signals on a port; you do not _send_ them.
- So time is discrete: an activation function does no async I/O with other components.

## The source

A **source** forwards whatever arrives to its output:

<!-- snippet: getting-started/stats#source -->
```go
source, err := component.New("source",
    component.WithInputs("in"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

The pipes do the broadcasting (wired below), not the component. In a real mesh the source often
reads a file or a database, and all consumers share that work.

## The reporter

The **reporter** has one input port per worker and combines the results:

<!-- snippet: getting-started/stats#report -->
```go
report, err := component.New("report",
    component.WithInputs("min", "max", "sum"),
    component.WithOutputs("out"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        summary := fmt.Sprintf("min=%v  max=%v  sum=%v",
            this.InputByName("min").Signals().FirstPayloadOrNil(),
            this.InputByName("max").Signals().FirstPayloadOrNil(),
            this.InputByName("sum").Signals().FirstPayloadOrNil(),
        )
        return this.OutputByName("out").PutSignals(signal.New(summary))
    }),
)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

`min`, `max` and `sum` sit at the same depth in the graph, so their results reach the reporter **in
the same cycle**, and it activates once with all three. For paths of different length, wait
explicitly: see [Waiting for inputs](Components#waiting-for-inputs).

## Add the components

<!-- snippet: getting-started/stats#add -->
```go
if err := fm.AddComponents(source, minC, maxC, sumC, report); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

> [!IMPORTANT]
> A component takes part in a run only once it is added to the mesh. `AddComponents` returns an
> error for an invalid component, a duplicate name, or a component that already belongs to another
> mesh. Add many components in one call: each call re-sorts the mesh.

## Connect them with pipes

A pipe goes from an output port to an input port. One `PipeTo` call with several destinations is a
**fan-out**. `port.MultiPipe` wires a list of edges and names the one that fails:

<!-- snippet: getting-started/stats#pipes -->
```go
// Fan-out: source broadcasts to all three workers.
if err := source.OutputByName("out").PipeTo(
    minC.InputByName("in"),
    maxC.InputByName("in"),
    sumC.InputByName("in"),
); err != nil {
    log.Fatal(err)
}

// Fan-in: each worker reports to its own port on the reporter.
if err := port.MultiPipe(
    port.Pipe{From: minC.OutputByName("out"), To: report.InputByName("min")},
    port.Pipe{From: maxC.OutputByName("out"), To: report.InputByName("max")},
    port.Pipe{From: sumC.OutputByName("out"), To: report.InputByName("sum")},
); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

This wiring *is* the program. To add a median, you add one component and two pipes; no existing
code changes.

## Seed the input

Put the numbers on the source's input. `PutPayloads` makes one signal per value:

<!-- snippet: getting-started/stats#seed -->
```go
if err := source.InputByName("in").PutPayloads(4, 8, 15, 16, 23, 42); err != nil {
    log.Fatal(err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

There is no special start API. You put signals on the inputs of your entry components. Putting
signals triggers nothing by itself: it is like appending to a slice.

## Run the mesh

<!-- snippet: getting-started/stats#run -->
```go
ri, err := fm.Run(ctx)
if err != nil {
    log.Fatal("mesh failed: ", err)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

`Run` blocks. It activates the components in waves, one **cycle** at a time, until the mesh stops:
on an error, a panic, a limit, or naturally, when a cycle activates nothing. The natural stop is the
normal case. See [Running a mesh](Running-a-mesh).

## Read the result

<!-- snippet: getting-started/stats#result output -->
```go
result := report.OutputByName("out").Signals().FirstPayloadOrDefault("")
fmt.Println("Result:", result)
fmt.Println("Cycles:", ri.Cycles.Len())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>

<details>
<summary>Output</summary>

```text
Result: min=4  max=42  sum=108
Cycles: 4
```

</details>
<!-- /snippet -->

Four cycles: `source` in the first, the three workers together in the second, `report` in the third,
and a fourth in which nothing activates, so the mesh stops.

You have built your first F-Mesh.

## The whole program

<details>
<summary>main.go</summary>

<!-- snippet: getting-started/stats -->
```go
// The quick start mesh: min, max and sum of a list of numbers, computed
// concurrently and combined by a reporter.
//
// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Getting-started
package main

import (
    "context"
    "fmt"
    "log"
    "slices"

    "github.com/hovsep/fmesh"
    "github.com/hovsep/fmesh/component"
    "github.com/hovsep/fmesh/port"
    "github.com/hovsep/fmesh/signal"
)

func main() {
    ctx := context.Background()

    fm, err := fmesh.New("stats")
    if err != nil {
        log.Fatal(err)
    }

    // worker reads every number on "in" and reduces them to one result on "out".
    worker := func(name string, reduce func([]int) int) *component.Component {
        c, err := component.New(name,
            component.WithInputs("in"),
            component.WithOutputs("out"),
            component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
                var nums []int
                for s := range this.InputByName("in").Signals().All() {
                    n, err := s.As[int]() // a non-int payload is an error, not a panic
                    if err != nil {
                        return err
                    }
                    nums = append(nums, n)
                }
                return this.OutputByName("out").PutSignals(signal.New(reduce(nums)))
            }),
        )
        if err != nil {
            log.Fatal(err)
        }
        return c
    }

    minC := worker("min", slices.Min[[]int])
    maxC := worker("max", slices.Max[[]int])
    sumC := worker("sum", func(nums []int) int {
        total := 0
        for _, n := range nums {
            total += n
        }
        return total
    })

    source, err := component.New("source",
        component.WithInputs("in"),
        component.WithOutputs("out"),
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
        }),
    )
    if err != nil {
        log.Fatal(err)
    }

    report, err := component.New("report",
        component.WithInputs("min", "max", "sum"),
        component.WithOutputs("out"),
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            summary := fmt.Sprintf("min=%v  max=%v  sum=%v",
                this.InputByName("min").Signals().FirstPayloadOrNil(),
                this.InputByName("max").Signals().FirstPayloadOrNil(),
                this.InputByName("sum").Signals().FirstPayloadOrNil(),
            )
            return this.OutputByName("out").PutSignals(signal.New(summary))
        }),
    )
    if err != nil {
        log.Fatal(err)
    }

    if err := fm.AddComponents(source, minC, maxC, sumC, report); err != nil {
        log.Fatal(err)
    }

    // Fan-out: source broadcasts to all three workers.
    if err := source.OutputByName("out").PipeTo(
        minC.InputByName("in"),
        maxC.InputByName("in"),
        sumC.InputByName("in"),
    ); err != nil {
        log.Fatal(err)
    }

    // Fan-in: each worker reports to its own port on the reporter.
    if err := port.MultiPipe(
        port.Pipe{From: minC.OutputByName("out"), To: report.InputByName("min")},
        port.Pipe{From: maxC.OutputByName("out"), To: report.InputByName("max")},
        port.Pipe{From: sumC.OutputByName("out"), To: report.InputByName("sum")},
    ); err != nil {
        log.Fatal(err)
    }

    if err := source.InputByName("in").PutPayloads(4, 8, 15, 16, 23, 42); err != nil {
        log.Fatal(err)
    }

    ri, err := fm.Run(ctx)
    if err != nil {
        log.Fatal("mesh failed: ", err)
    }

    result := report.OutputByName("out").Signals().FirstPayloadOrDefault("")
    fmt.Println("Result:", result)
    fmt.Println("Cycles:", ri.Cycles.Len())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/2o-AdNrJcgG) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/getting-started/stats/main.go)</sup>
<!-- /snippet -->

</details>

## Why not functions and goroutines?

For a one-off calculation a plain function is fine. But to run three calculations concurrently and
combine their results, plain Go needs three goroutines, a `sync.WaitGroup` or channels, and manual
result collection.

Here you wrote none of that:

- `min`, `max` and `sum` run in parallel because they are ready in the same cycle;
- ports buffer the data;
- the reporter fires once all three results arrive.

As the graph grows (more stages, fan-out, feedback loops), this matters more. You describe **how
data flows**; the framework runs it, deterministically: the same input gives the same output on
every run.

## Error handling

Methods that can fail return `error` last: `fmesh.New`, `component.New`, `AddComponents`,
`PutSignals`, `PutPayloads`, `PipeTo`, `Run`. Check each one in real code.

Lookups like `ComponentByName` and `InputByName` return `nil` for a name that does not exist: see
[Port lookups return nil](Caveats#port-lookups-return-nil).

## Next steps

- **[Core concepts](Core-concepts)**: the mental model in one page
- **[Components](Components)**: state, waiting for inputs, retries, nested meshes
- **[Hooks](Hooks)**: logging, monitoring and custom logic at key points of a run
- **[Ready-made plugins](Ready-made-plugins)**: profile, autowire, schedule and feed a mesh
