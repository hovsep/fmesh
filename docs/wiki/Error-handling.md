A component reports a problem by returning an error, or by panicking. The mesh's **error handling
strategy** decides whether that stops the run. This page covers both sides, plus retries, panics and
the errors `Run` can return.

## Returning errors

Return `nil` on success, and an error to report a problem. Wrap errors with context, so the
message leads to the cause:

<!-- snippet: errors/returning#func -->
```go
func double(ctx context.Context, this *component.Component) error {
    // Written before the error: still sent downstream under a tolerant strategy.
    if err := this.OutputByName("log").PutPayloads("activated"); err != nil {
        return err
    }

    // An error on an empty port (signal.ErrNoSignalsInGroup) or a non-int payload
    n, err := this.InputByName("in").Signals().FirstAs[int]()
    if err != nil {
        return fmt.Errorf("reading in: %w", err)
    }
    return this.OutputByName("out").PutPayloads(n * 2)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/YQPPUBb5DFb) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/returning/main.go)</sup>
<!-- /snippet -->

<!-- snippet: errors/returning#body output -->
```go
c, err := component.New("double",
    component.WithInputs("in"),
    component.WithOutputs("out", "log"),
    component.WithActivationFunc(double),
)
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("in").PutPayloads("not a number")
r := c.MaybeActivate(context.Background())
fmt.Println(r.Code(), r.IsError())
fmt.Println(r.Err())
fmt.Println(c.OutputByName("log").Signals().FirstPayloadOrNil())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/YQPPUBb5DFb) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/returning/main.go)</sup>

<details>
<summary>Output</summary>

```text
Failed true
component returned an error: reading in: signal payload is string, not int
activated
```

</details>
<!-- /snippet -->

- Under the default strategy the first error stops the mesh, and `Run` returns an error that names
  the component.
- Under a tolerant strategy the mesh keeps running, and the signals the component put on its
  outputs **before** the error are still sent downstream (`activated` above).
- A failed activation clears its inputs like a successful one. Only [waiting](Components#waiting-for-inputs)
  keeps inputs.

## Error handling strategies

`fmesh.WithErrorHandlingStrategy` sets how the mesh reacts to component errors and panics:

| Strategy | Behavior |
|----------|----------|
| `StopOnFirstErrorOrPanic` (default) | Stop on the first error or panic; `Run` returns `ErrHitAnErrorOrPanic` |
| `StopOnFirstPanic` | Continue on errors; stop on a panic with `ErrHitAPanic` |
| `IgnoreAll` | Continue on errors and panics |

The same failing component under each strategy. `flaky` puts what it read on its output, then fails
on `"bad"`:

<!-- snippet: errors/strategies#body output -->
```go
for _, s := range []struct {
    name     string
    strategy fmesh.ErrorHandlingStrategy
}{
    {"StopOnFirstErrorOrPanic", fmesh.StopOnFirstErrorOrPanic}, // the default
    {"StopOnFirstPanic", fmesh.StopOnFirstPanic},
    {"IgnoreAll", fmesh.IgnoreAll},
} {
    fm, sink := newMesh(s.strategy)
    _ = fm.ComponentByName("flaky").InputByName("in").PutPayloads("bad", "good")

    ri, err := fm.Run(context.Background())
    fmt.Println(s.name)
    fmt.Println("  Run error:", err)
    fmt.Println("  cycles with errors:", ri.Cycles.Count(func(c *cycle.Cycle) bool { return c.HasActivationErrors() }))
    fmt.Println("  sink got:", sink.OutputByName("out").Signals().Len())
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/b4K45LiCUYv) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/strategies/main.go)</sup>

<details>
<summary>Output</summary>

```text
StopOnFirstErrorOrPanic
  Run error: f-mesh hit an error or panic and will be stopped, cycle # 1, activation errors: component flaky has activation error: component returned an error: bad input
  cycles with errors: 1
  sink got: 0
StopOnFirstPanic
  Run error: <nil>
  cycles with errors: 1
  sink got: 1
IgnoreAll
  Run error: <nil>
  cycles with errors: 1
  sink got: 1
```

</details>
<!-- /snippet -->

- When the strategy stops the mesh, the last cycle is not drained, so `sink` gets nothing. See
  [A stopping error discards its siblings' work](Caveats#a-stopping-error-discards-its-siblings-work).
- When the mesh continues, `Run` does not return the error. Find it in the
  [cycle history](Inspecting-a-run), in an `AfterActivation` hook, or through an error output port
  piped to a handler component (see [Error side-channels](Patterns-and-recipes#error-side-channels)).

An unknown strategy never reaches `Run`: `fmesh.New` rejects it with
`fmesh.ErrUnsupportedErrorHandlingStrategy`.

## Retrying on error

`component.WithRetry(n)` runs the activation function up to `n` times while it returns an error:

<!-- snippet: errors/retry#body output -->
```go
attempts := 0
c, err := component.New("api",
    component.WithInputs("request"),
    component.WithOutputs("response"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        attempts++
        if err := this.OutputByName("response").PutPayloads(fmt.Sprint("attempt ", attempts)); err != nil {
            return err
        }
        if attempts < 3 {
            return errors.New("connection reset")
        }
        return nil
    }),
    component.WithRetry(3), // up to 3 attempts in total
)
if err != nil {
    log.Fatal(err)
}
ctx := context.Background()

_ = c.InputByName("request").PutPayloads("GET /")
r := c.MaybeActivate(ctx)
// Success on any attempt is a success, and a failed attempt's outputs are removed.
fmt.Println(r.Code(), slices.Collect(c.OutputByName("response").Signals().Payloads()))

// All attempts fail: one error per attempt.
down, err := component.New("down",
    component.WithInputs("request"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        return errors.New("connection refused")
    }),
    component.WithRetry(3),
)
if err != nil {
    log.Fatal(err)
}
_ = down.InputByName("request").PutPayloads("GET /")
r = down.MaybeActivate(ctx)
fmt.Println(r.Code(), len(r.Errors()))
fmt.Println(r.Err())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/qQcLR5lM4Dw) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/retry/main.go)</sup>

<details>
<summary>Output</summary>

```text
Success [attempt 3]
Failed 3
component returned an error: attempt 1 of 3: connection refused
component returned an error: attempt 2 of 3: connection refused
component returned an error: attempt 3 of 3: connection refused
```

</details>
<!-- /snippet -->

- **Success on any attempt** is a success. The earlier errors are dropped.
- **All attempts fail:** the activation fails with one error per attempt (`attempt 1 of 3: ...`).
  `errors.Is` still finds your error.
- **Only errors are retried.** A panic, even on the first attempt, ends the activation at once. A
  "waiting for inputs" result is not retried either.
- **A canceled context** (or the mesh time limit) stops the retries.
- **Outputs do not pile up.** Signals a failed attempt put on the output ports are removed before
  the next attempt. Signals the ports held before the activation are kept.
- **State does not leak** between attempts: each attempt starts from the keys and values the
  activation found. The copy is shallow: a map or slice in `State` changed in place stays changed.
- **Hooks:** `BeforeActivation` and `AfterActivation` run once, around all the attempts, and
  `AfterActivation` sees the final result. Port hooks do run during the output reset: `OnClear` on
  each output port a failed attempt changed, and `OnSignalsAdded` when the port's earlier signals
  are put back.

### Choosing which errors to retry

`component.WithRetryIf` adds a check between attempts. It gets the attempt number (from 1) and that
attempt's error, and returns `true` to try again. It is also the place to wait before the next
attempt (backoff):

<!-- snippet: errors/retry-if#body output -->
```go
var errTemporary = errors.New("temporary")

calls := 0
c, err := component.New("api",
    component.WithInputs("request"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        calls++
        if calls == 2 {
            return errors.New("permanent: bad request")
        }
        return fmt.Errorf("call %d: %w", calls, errTemporary)
    }),
    component.WithRetry(5), // still the maximum number of attempts
    component.WithRetryIf(func(ctx context.Context, attempt int, err error) bool {
        if !errors.Is(err, errTemporary) {
            return false // retry only temporary errors
        }
        select { // back off before the next attempt
        case <-time.After(time.Duration(attempt) * 10 * time.Millisecond):
            return true
        case <-ctx.Done():
            return false // do not wait past a canceled run
        }
    }),
)
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("request").PutPayloads("GET /")
r := c.MaybeActivate(context.Background())
fmt.Println(calls, r.Err())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/EVh-8U_3M2C) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/retry-if/main.go)</sup>

<details>
<summary>Output</summary>

```text
2 component returned an error: attempt 1 of 5: call 1: temporary
component returned an error: attempt 2 of 5: permanent: bad request
```

</details>
<!-- /snippet -->

- It runs only **between** attempts: not after a success, not after the last attempt, not after a
  panic or "waiting for inputs", and not when the context is done.
- Returning `false` ends the activation with the errors of the attempts made so far.
- A wait must watch `ctx.Done()`, or a canceled run waits for it.
- It needs `WithRetry(n)` with `n >= 2`; otherwise `component.New` returns an error. The order of
  the two options does not matter.

The [retry example](https://github.com/hovsep/fmesh-examples/tree/main/patterns/retry) puts both in a
full mesh.

## Panics

A panic in an activation function or a component hook never crashes the process. It is recovered
and becomes the activation's error, a `*component.PanicError`, and the result is
`ActivationCodePanicked`. Its message is one line, so logs stay readable; the stack trace is kept
apart:

<!-- snippet: errors/panic#body output -->
```go
parser, err := component.New("parser",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        fields := []string{"a", "b"}
        _ = fields[this.InputByName("in").Signals().Len()+2] // index out of range
        return nil
    }),
)
if err != nil {
    log.Fatal(err)
}
fm, err := fmesh.New("mesh")
if err != nil {
    log.Fatal(err)
}
if err := fm.AddComponents(parser); err != nil {
    log.Fatal(err)
}
_ = parser.InputByName("in").PutPayloads("x")

_, err = fm.Run(context.Background()) // the panic is recovered: the process survives
fmt.Println(err)

var panicErr *component.PanicError
if errors.As(err, &panicErr) {
    fmt.Println(panicErr.ComponentName, "panicked with:", panicErr.Value)
    fmt.Println("stack trace kept:", len(panicErr.StackTrace()) > 0)
}
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/HH9k1o0H1Bn) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/panic/main.go)</sup>

<details>
<summary>Output</summary>

```text
f-mesh hit an error or panic and will be stopped, cycle # 1, activation panics: component parser has activation error: panicked: runtime error: index out of range [3] with length 2
parser panicked with: runtime error: index out of range [3] with length 2
stack trace kept: true
```

</details>
<!-- /snippet -->

If the panic value is an `error`, `errors.Is` reaches it:

<!-- snippet: errors/panic-error#body output -->
```go
var ErrBadInput = errors.New("bad input")

c, err := component.New("c",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
        panic(ErrBadInput)
    }),
)
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("in").PutPayloads(1)
r := c.MaybeActivate(context.Background())
fmt.Println(r.Code(), r.IsPanic(), errors.Is(r.Err(), ErrBadInput))
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/6d3cgkdph3Q) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/panic-error/main.go)</sup>

<details>
<summary>Output</summary>

```text
Finished with panic true true
```

</details>
<!-- /snippet -->

A mesh logger at `slog.LevelDebug` logs the full stack of every panic, so you rarely need
`errors.As` while debugging. Panics in mesh hooks, and in port hooks fired by the drain or by your
own calls, are **not** recovered: they reach the caller of `Run` (or `New`, `AddComponents`,
`PipeTo`, `PutSignals`). See [Hooks: errors](Hooks#errors-in-hooks).

## Where a failure happened

An activation result's code says **what** happened, not where. A failing `BeforeActivation` or
`AfterActivation` hook gives `ActivationCodeFailed` and adds a `*component.HookError` to the result's
errors, with `Hook` naming the hook group; the function's own errors stay. A panicking hook's
`HookError` wraps the `*component.PanicError`.

<!-- snippet: errors/hook-error#body output -->
```go
c, err := component.New("c",
    component.WithInputs("in"),
    component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
    component.WithHooks(func(h *component.Hooks) {
        h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
            return errors.New("audit log is full")
        })
    }),
)
if err != nil {
    log.Fatal(err)
}
_ = c.InputByName("in").PutPayloads(1)
r := c.MaybeActivate(context.Background())
fmt.Println(r.Code())

if hookErr, ok := errors.AsType[*component.HookError](r.Err()); ok {
    fmt.Println("failed in", hookErr.Hook)
}
fmt.Println(r.Err())
```

<sup>[▶ Run in the Go Playground](https://go.dev/play/p/La10OL8PmDp) · [Source](https://github.com/hovsep/fmesh/blob/main/docs/snippets/errors/hook-error/main.go)</sup>

<details>
<summary>Output</summary>

```text
Failed
failed in afterActivation
afterActivation hook failed: audit log is full
```

</details>
<!-- /snippet -->

## Activation result codes

| Code | `String()` | Meaning |
|------|-----------|---------|
| `ActivationCodeOK` | `Success` | Success |
| `ActivationCodeNoInput` | `No input` | No input signals, so no activation. Never in the run history; only `MaybeActivate` returns it |
| `ActivationCodeFailed` | `Failed` | The activation function returned an error, or a hook failed |
| `ActivationCodePanicked` | `Finished with panic` | The activation function or a component hook panicked |
| `ActivationCodeWaitingForInputsClear` | `Waiting for input (clear)` | Waiting; the inputs are cleared |
| `ActivationCodeWaitingForInputsKeep` | `Waiting for input (keep)` | Waiting; the inputs are kept for the next cycle |

`IsError()` is true for `ActivationCodeFailed`, `IsPanic()` for `ActivationCodePanicked`,
`IsWaiting()` for both waiting codes, and `KeepsInputs()` only for
`ActivationCodeWaitingForInputsKeep`.

## Errors Run can return

Match them with `errors.Is`:

| Error | When |
|-------|------|
| `fmesh.ErrNoComponents` | The mesh has no components. Fails validation before any cycle |
| `fmesh.ErrReachedMaxAllowedCycles` | The cycle limit was reached (`WithCyclesLimit`; the limit is exact) |
| `fmesh.ErrTimeLimitExceeded` | The time limit was exceeded (`WithTimeLimit`) |
| `fmesh.ErrRunCanceled` | The caller's context was canceled or hit its own deadline. Wraps `ctx.Err()` |
| `fmesh.ErrLivelockDetected` | No progress for `WithLivelockThreshold` cycles in a row. The message names the stuck components |
| `fmesh.ErrHitAnErrorOrPanic` | An error or panic under `StopOnFirstErrorOrPanic` |
| `fmesh.ErrHitAPanic` | A panic under `StopOnFirstPanic` |
| `fmesh.ErrFailedToDrain` | Moving signals between cycles failed (a port hook refused them) |
| `fmesh.ErrAlreadyRunning` | Another `Run` of the same mesh is in progress. Returned at once, with a nil `RuntimeInfo` |

A natural stop returns `nil`. Every structure change during a run fails with
`fmesh.ErrStructureLocked`.

## Validation

You never validate by hand:

- `AddComponents` rejects an invalid component at once, for example one with no activation
  function.
- Every `Run` first validates the mesh structure (component and port ownership, all pipes inside
  the same mesh), so a miswired mesh fails fast with the same error every time.
