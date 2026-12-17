A mesh is plain Go, so it is tested with plain `go test`. Each program on this page prints what a
test would assert: put the same code in a `TestXxx` function and replace the prints with checks.

> [!IMPORTANT]
> Run mesh tests with the race detector: `go test -race ./...`. Components of one cycle run
> concurrently, and the race detector reliably catches a payload changed by two destinations
> ([Caveats](Caveats#payloads-are-shared-between-destinations)).

## A component in isolation

`MaybeActivate` runs one component outside any mesh: it activates only when an input has signals,
and returns the `ActivationResult` the mesh would record. Check its code and error, then the
outputs:

<!-- snippet: testing/component output -->
```go
// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Testing
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/hovsep/fmesh/component"
)

func main() {
    c, err := component.New("double",
        component.WithInputs("in"),
        component.WithOutputs("out"),
        component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
            n, err := this.InputByName("in").Signals().FirstAs[int]()
            if err != nil {
                return err
            }
            return this.OutputByName("out").PutPayloads(n * 2)
        }),
    )
    if err != nil {
        log.Fatal(err)
    }
    ctx := context.Background()

    fmt.Println(c.MaybeActivate(ctx).Code()) // no input, no activation

    _ = c.InputByName("in").PutPayloads(21)
    result := c.MaybeActivate(ctx)
    fmt.Println(result.Code() == component.ActivationCodeOK, c.OutputByName("out").Signals().FirstPayloadOrNil())

    _ = c.ClearInputs(ctx) // MaybeActivate leaves inputs alone: the mesh's drain clears them
    _ = c.InputByName("in").PutPayloads("not a number")
    result = c.MaybeActivate(ctx)
    fmt.Println(result.Code(), result.Err())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/Du0YomirZpy) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/testing/component/main.go)</sup>

<details>
<summary>Output</summary>

```text
No input
true 42
Failed component returned an error: signal payload is string, not int
```

</details>
<!-- /snippet -->

- `MaybeActivate` leaves inputs alone, because in a mesh the drain clears them. Call
  `ClearInputs(ctx)` between cases, or build a fresh component per case.
- Outputs stay on the output ports, so read them right after the activation.
- Result codes and errors: [Inspecting a run](Inspecting-a-run#activation-results).

## A whole mesh: hooks as probes

For whole-mesh behavior, observe through hooks instead of changing components. A component
`AfterActivation` hook collects a time series without the component knowing:

<!-- snippet: testing/probes#probe -->
```go
var series []float64
err = thermostat.SetupHooks(func(h *component.Hooks) {
    h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
        if out := ac.Component.OutputByName("temp"); out.HasSignals() {
            series = append(series, out.Signals().FirstPayloadOrDefault(0.0))
        }
        return nil
    })
})
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/_1cVAgdaWnr) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/testing/probes/main.go)</sup>
<!-- /snippet -->

**Assert properties, not exact values**: a value only grows, oscillates, stays within bounds, or
settles. They survive changes to the model; exact sequences do not.

<!-- snippet: testing/probes#assert output -->
```go
// Assert properties, not exact values: they survive changes to the model.
fmt.Println("stopped on its own:", err == nil)
fmt.Println("stays within 15..22:", slices.Min(series) >= 15 && slices.Max(series) <= 22)
fmt.Println("overshoots, then settles at 20:", slices.Max(series) > 20 && series[len(series)-1] == 20)
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/_1cVAgdaWnr) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/testing/probes/main.go)</sup>

<details>
<summary>Output</summary>

```text
stopped on its own: true
stays within 15..22: true
overshoots, then settles at 20: true
```

</details>
<!-- /snippet -->

- **Check how the run ended.** `Run` returns `nil` on a natural stop. Tell limits apart with
  `errors.Is`: `fmesh.ErrReachedMaxAllowedCycles`, `fmesh.ErrTimeLimitExceeded`,
  `fmesh.ErrLivelockDetected`. A component's error is found the same way, by its sentinel.
- **Read the report.** `RuntimeInfo` lists each cycle's activation results:
  [Inspecting a run](Inspecting-a-run).
- **Bound simulated time, not wall time.** Stop on a cycle count (`WithCyclesLimit`) or from a
  hook that watches the simulated clock. Wall-time limits make tests flaky on a busy CI runner.
- **Unit-test helpers apart from the mesh**: payload packing, routing tables, factories.

## Debugging a failing test

- `fmesh.WithLogger` with a `slog` text handler shows every cycle and activation:
  [Configuration](Configuration).
- The [debugger](Tools#debugger) pauses between cycles, and its methods (`WaitPaused`, `Snapshot`,
  `Step`) work from a test.
- [Export](Export) a cycle (`ExportCycle`) to see which component failed or waited.
