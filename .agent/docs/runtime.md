# Runtime — execution model

How a mesh runs. Source: `run.go` (`Run`, `runCycle`, `drainComponents`), `stop.go` (`mustStop`),
`livelock.go`, `component/activation.go`, `component/activation_result.go`.

## Run loop

`FMesh.Run(ctx)` returns `(*RuntimeInfo, error)`.

**Run guard**, before step 0: `running atomic.Bool` on `FMesh`, set by CAS. A second `Run` while
one is in progress (another goroutine, or any hook or activation function of the running mesh,
`afterRun` included) returns `nil, ErrAlreadyRunning` at once and touches nothing. Not a lock:
waiting from inside the running mesh would deadlock. Released by the first defer `Run` registers,
so it runs last, after `afterRun` and the runtime info reset, on every return path including panics.

**Structure lock**: the same flag freezes the mesh's structure for the whole `Run`. The mesh's
component collection is built with `fm.running.Load` as its `locked` func, each component hands its
own `structureLocked` (owner collection locked?) to its two port collections, and a port asks its
owner. So adding or removing components or ports, attaching ports and `PipeTo` (either end) fail
with `ErrStructureLocked` and change nothing, from activations, every mesh hook and other
goroutines alike. Per mesh: a mesh built and run inside an activation is not locked. Selections
(`Filter`, `ByNames`) are read-only groups, so there is nothing to lock. It is a guard, not synchronization: a
change racing the very start of `Run` from another goroutine is still unsupported.

Steps:

0. **`cleanUpPreviousRun`** — clears all output ports (no signal build-up between runs) and
   starts the run clock on the fresh `RuntimeInfo` that `New` or the previous run's reset (step 6)
   left behind. A mesh is re-runnable. It gets the caller's context,
   without the time-limit deadline.
1. **Time-limit deadline** — when `TimeLimit > 0`, `Run` wraps the context with
   `context.WithTimeout(ctx, TimeLimit)`. The limit is a real deadline that reaches activation
   functions, not only a check between cycles. It must come **after** the clock starts:
   `contextError` tells the time limit from a caller's cancellation by run duration, so the
   deadline must not fire before that duration reaches the limit. This context goes to every
   activation function, hook and the drain.
2. **`beforeRun` hooks** — include a **default hook that validates mesh structure**: both ends of
   every pipe (each port records the other end, `Port.Pipes()`) must be ports of components this
   mesh holds, compared by identity, so a same-named component of another mesh or a free port
   fails, naming the pipe and the bad end (removing a port or component unpipes it, so removal
   leaves no such pipe). It runs on **every** `Run`,
   in component-name order (deterministic errors). An empty mesh fails here with
   `fmesh.ErrNoComponents`, so it never runs a cycle and user `BeforeRun` hooks do not fire.
3. An already-canceled context stops here: **zero** cycles run.
4. **Loop** (`runStep`): `deliverWaiting` → `runCycle` → `mustStop` → `drainComponents`. Stop
   conditions are checked **before** the drain, so the final cycle's outputs are not flushed.
   With an inbox (`WithInbox`, see "Inbox" below), a natural stop or a livelock waits on the
   inbox instead of stopping.
5. **`afterRun` hooks** fire in a defer. Their error is joined to the run's own error, if it has
   one.
6. **Runtime info reset** — a defer of its own, registered before the `afterRun` one so it runs
   after it: the mesh drops the run's `RuntimeInfo` (the caller keeps it) even when an `afterRun`
   hook panics. Anything `Run` must undo on return gets its own defer, never a line after a hook
   call.

### Cycle history

`RuntimeInfo.Cycles` holds executed cycles — the main observability surface.
- By default it keeps the last 1000 cycles, the same as the default cycles limit: a run on the
  default config keeps all of its cycles, and a run with `WithUnlimitedCycles` keeps a sliding
  window instead of growing for its whole life. `WithUnlimitedCyclesHistory()` keeps every cycle
  and grows without bound (see "Scaling").
- `fmesh.WithCyclesHistoryLimit(n)` keeps only the last `n` cycles. The container enforces it
  (`cycle.Group.SetLenLimit`, set in `newRuntimeInfo`): `Add` evicts the oldest, so the run loop
  cannot bypass it.
- Cycle *numbers* keep counting after eviction (the next number comes from the last cycle, not the
  group length).

For any other retention policy (first N, every k-th, errors only), use a mesh-level `AfterCycle`
hook, which gets each cycle as it completes. Pair it with `WithCyclesHistoryLimit(1)` to keep the
engine's own memory minimal. Keeping the first N cycles:

```go
var startup []*cycle.Cycle
err := fm.SetupHooks(func(h *fmesh.Hooks) {
    h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
        if cc.Cycle.Number() <= N {
            startup = append(startup, cc.Cycle)
        }
        return nil
    })
})
```

The hook runs synchronously in the run loop. Keep it cheap, or hand the cycle to a buffered channel
read by your own goroutine (the same pattern streams history to disk or a store).

## One cycle (`runCycle`)

- `beforeCycle` hooks, then every ready component's `MaybeActivate(ctx)` on a pool of at most
  `MaxConcurrency` goroutines (default `GOMAXPROCS`; `WithUnlimitedConcurrency` gives each its own
  goroutine), then `wg.Wait()`, then `afterCycle` hooks. There is no ordering between components
  within a cycle.
- **Why a pool.** A goroutine started for one activation must grow its stack on the first real
  call. That copy cost more than the activation itself (27% of CPU in the throughput benchmark),
  and shrinking frames only moves it to the next call. Workers keep their grown stacks.
- Each activation writes its result into its own slot (indexed by name order), so collecting
  results takes no lock. The cycle receives them in one sorted batch.
- A blocking activation holds a worker. Activation functions must not wait on each other within a
  cycle, so this never deadlocks a correct mesh, but I/O-bound meshes may want a higher limit.
- `MaybeActivate` returns `ActivationCodeNoInput` without running the function when **no input port
  has signals**. One signal on any input makes a component ready — the activation function must
  handle partial inputs itself (or return a waiting sentinel).
- Only results of ready components are recorded. `NoInput` results are never added to
  `Cycle.ActivationResults()`, so a missing `ByName(name)` entry means "no input that cycle".
  Consumers of `RuntimeInfo` (including hooks) must treat a nil result as not activated. Waiting,
  error, panic and `HookFailed` results are always recorded. This keeps sparse meshes (pipelines,
  rings) free of noise.
- The cycle is always added to `RuntimeInfo.Cycles`, even when it failed. It is added after
  `afterCycle` runs, so that hook sees it only as `cc.Cycle`, not as `Cycles.Last()`.

## Activation

`activate` runs these stages. Each recovers its own panic, so no stage re-runs:

1. State load (`stateBackend.load`, a no-op without a state store). If it fails, the activation
   function is skipped and the result is `StateFailed`.
2. `BeforeActivation` hooks. If one fails, the activation function is skipped and the result is
   `HookFailed`.
3. The activation function.
4. `AfterActivation` hooks — run exactly once, whatever happened before.
5. State settle (`stateBackend.settle`): commit or roll back, see Component state below. A failed
   commit turns the result into `StateFailed`.

Result codes (`component/activation_result.go`): `OK`, `NoInput`, `ReturnedError`, `Panicked`,
`WaitingForInputsClear`, `WaitingForInputsKeep`, `HookFailed`, `StateFailed`.

- A panic in the function or a hook is recovered with its stack and becomes a `Panicked` result
  carrying a `*component.PanicError`. A component panic never crashes the mesh; the error strategy
  decides whether the run stops.
- How hook failures and hook panics re-code the result: [hooks.md](hooks.md).
- `IsError()` is true for `ReturnedError`, `HookFailed` and `StateFailed`, so hook and state store
  failures stop the mesh under `StopOnFirstErrorOrPanic` and surface in `Run`'s error.

## Waiting-for-inputs protocol

Sentinels in `component/errors.go`, returned **by activation functions**. They are control flow,
not failures:

| Sentinel | Code | Inputs |
|---|---|---|
| `ErrWaitDroppingInputs` (or bare `ErrWaitingForInputs`) | `WaitingForInputsClear` | **cleared** at drain |
| `ErrWaitKeepingInputs` | `WaitingForInputsKeep` | **kept** for the next cycle (accumulating, e.g. a join waiting for its second operand) |

Both wrap `ErrWaitingForInputs`, so `errors.Is(err, component.ErrWaitingForInputs)` means "waiting,
either mode". Waiting is not an error under any strategy. A waiting component's outputs are
flushed like any activation's: what it wrote before the wait goes out in that cycle's drain.

## Drain (`drainComponents`)

Runs after every non-final cycle, over activated components in **name order**
(`Collection.All`), so fan-in order is deterministic. Two passes, which cannot be merged
(flushing delivers into downstream inputs, and a single pass would clear them):

1. Clear the inputs of every activated component, except `WaitingForInputsKeep`.
2. `FlushOutputs` on every activated component, waiting ones included.

`Flush` sends **the same `*Signal` pointers** to every connected input, then clears the source —
only if every delivery succeeded (errors are joined). Flushing a port with no signals or no pipes is
a no-op.

## Stop conditions (`mustStop`, in order)

1. **Cycle limit** (default **1000**; `WithUnlimitedCycles` removes it) →
   `ErrReachedMaxAllowedCycles`. The limit is **exact**: the number of cycles that execute, not
   limit+1. It also requires `HasActivatedComponents()`, so a last allowed cycle that was already
   empty falls through to the natural stop instead of a false error.
2. **Time limit** (default **5s**; `WithUnlimitedTime` removes it) → `ErrTimeLimitExceeded`. It is
   also the run-context deadline, so an activation function that respects its context is
   interrupted. One that ignores it runs to completion, and the mesh stops after it returns.
3. **Context canceled** → `ErrRunCanceled`, wrapping `ctx.Err()` (`errors.Is(err,
   context.Canceled)` works). Checked **before** the error strategy: a canceled run makes activation
   functions return `ctx.Err()`, which would otherwise look like ordinary errors and hide why the
   mesh stopped. A caller deadline shorter than `TimeLimit` is reported as `ErrRunCanceled`, not
   `ErrTimeLimitExceeded` — `contextError` tells them apart by elapsed time.
4. **Error strategy** (`WithErrorHandlingStrategy`, default `StopOnFirstErrorOrPanic`; an unknown
   one fails `New` with `ErrUnsupportedErrorHandlingStrategy`) — checked **before** the natural
   stop, so errors are never swallowed:
   - `StopOnFirstErrorOrPanic` → `ErrHitAnErrorOrPanic` (includes hook failures)
   - `StopOnFirstPanic` → errors ignored; panics stop with `ErrHitAPanic`
   - `IgnoreAll` → run until a natural stop or a limit
5. **Natural stop** — no component activated in the last cycle → `nil`. The normal end. A mesh
   with a loopback pipe or a self-feeding component stops naturally only once it stops emitting
   into the loop.
6. **Livelock** (`WithLivelockThreshold(n)`, default **2**; `WithoutLivelockDetection` disables) →
   `ErrLivelockDetected`. After the natural stop (a livelocked cycle activated something) and last
   (a real error is always the better explanation).
   - A cycle is *stalled* when every activated component returned `ErrWaitKeepingInputs` **and**
     the mesh's pending signal count (after activation) equals the count the previous drain left.
     Both halves are needed: the first alone flags a component a hook or its own activation
     function feeds or consumes; the second alone flags a busy but idempotent mesh. The baseline is
     taken after the drain, so `n` is exact: a stall that starts right after a productive cycle
     stops the run `n` cycles later, not `n+1`.
   - `n` stalled cycles in a row end the run. The error names each waiting component with its empty
     and non-empty input ports, plus a count of components with no input signals.
   - A waiting component's outputs are flushed, so a cycle where a waiter holds signals on a
     **piped** output port is not stalled either (`anyOutputToFlush`, checked last and only over
     the activated components; the pending count is taken before the drain and would miss it). A
     waiter that writes nothing, or only to unpiped ports, moves no signals, and the next cycle is
     identical **as long as activation depends only on inputs**. A waiter that proceeds because
     of its `State()`, the clock or the outside world is a false positive (with an open inbox the
     mesh waits for the next message instead of failing); so is a hook that swaps
     signals one for one. The reverse: a keeping waiter that writes to a piped port on every wait
     is never stalled and runs to the cycle/time limit. Waiters that *drop* inputs never count as
     stalled: next cycle they have no input (a natural stop), unless what they wrote loops back to
     their own inputs. The pending count alone cannot tell, because
     it is taken before the drain clears the dropped inputs.

In tests that expect a limit: with defaults, an infinite busy mesh stops after 1000 cycles or 5s,
whichever comes first; a stalled mesh stops after 2 cycles via livelock detection.

### Inbox (`inbox.go`, `WithInbox`)

The only way into a running mesh. `config.Inbox` is copied to `fm.inbox` in `cleanUpPreviousRun`
and set to nil once a receive sees it closed, so a closed inbox costs nothing for the rest of the
run and the next run starts from the configured channel again (still closed: no waiting).
- **When it is read.** Only on the `Run` goroutine, between cycles, so ports keep their "touched
  only by the run loop" invariant and need no lock. `deliverWaiting` runs before every
  `runCycle` (so after the previous drain and baseline, and once after `BeforeRun`): it receives
  at most `max(len(inbox), 1)` messages without blocking, so a sender faster than the mesh cannot
  starve the next cycle, and an unbuffered inbox with a blocked sender still delivers.
- **Idle waits.** `canWaitForInbox`: when `mustStop` says stop with `nil` (natural) or
  `ErrLivelockDetected`, the inbox is open and the cycle limit leaves room for another cycle,
  `waitForInbox` blocks on the inbox and `ctx.Done()`. Closed → the original stop result. Context
  → `contextError` (time limit or cancel). Message → drain, baseline, then deliver it, so the
  livelock detector counts it as progress; `deliverWaiting` reads the rest at the top of the next
  step. Waiting runs no cycle; each idle spell leaves the one empty cycle (or the livelocked
  cycles) that triggered it in the history. The drain is skipped when stopping, as before, so a
  livelocked mesh whose inbox closes leaves its outputs on the output ports exactly as without an
  inbox. A drain failure after a message arrived stops the run and drops that message too.
- **Waiters reach the wait only through livelock detection.** A component returning
  `ErrWaitKeepingInputs` activates every cycle, so the cycle is never empty. With detection off
  the mesh busy-spins to the cycle/time limit instead of waiting. A message that does not satisfy
  the waiter costs `threshold` more cycles before the next wait.
- **Determinism**: per-boundary batches depend on timing; order within and after a batch follows
  the usual rules.
- **Delivery** (`deliver`) resolves `Component`/`Port` by name through `InputByName` (so an output
  port name is "no input port") and puts via `port.PutSignalGroupsContext`, so `OnSignalsAdded` gets
  the run context and a failing hook rolls the port back. Any failure, or a nil `Signals`, stops
  the run with `ErrInboxDeliveryFailed`; the failing message is dropped, the rest stay on the
  channel. An empty group is skipped (no hook call).
- The mesh never closes the inbox and never writes to it. The buffer is the backpressure.

### Cancellation is cooperative

Go cannot preempt a goroutine, so:
- The context is checked **between cycles**. A started cycle always runs to completion.
- An activation function that ignores its context blocks the mesh while it runs; `Run` cannot
  return before `wg.Wait()`.
- So a mesh is only as interruptible as its slowest activation function. Pass the context to
  anything that blocks; check `ctx.Err()` in long loops.
- An already-canceled context runs **zero** cycles.

### Panic reporting

- A recovered panic is a `*component.PanicError` with the component name, the panic value and the
  stack.
- `Error()` is **one line** (`panicked: <value>`), so logs and assertions stay readable. Get the
  stack with `errors.As` and `StackTrace()`; the run loop's default `AfterCycle` hook logs it (`stack`
  attribute) when the mesh logger is enabled at `slog.LevelDebug`.
- `Unwrap` returns the panic value when it is an `error`, so `errors.Is` reaches what was thrown.
- To build a run error from a cycle, use `cycleFailures`, not `AllErrorsCombined`/
  `AllPanicsCombined` passed to `%w` directly: a nil error in `%w` renders `%!w(<nil>)`.

## Scaling characteristics (measured)

Measured July 2026 on an 8-core / 16 GiB arm64 laptop. The numbers are machine-specific; the
complexity classes are what lasts.

- **Width scales near-linearly.** ~1.5–4 µs of scheduler overhead per component per cycle, and
  ~300 B of heap per component. A 10⁶-component mesh builds in ~2 s and runs one wave in ~10 s. But
  with `WithUnlimitedConcurrency`, `runCycle` starts one goroutine per ready component per cycle
  (each grows to ~16 KB of stack), so a wave across 10⁷ components needs tens of GiB of stacks
  alone. The default worker pool keeps that to `GOMAXPROCS` stacks.
- **Idle components cost a walk, not a port scan.** Each cycle still visits every component
  (readiness check, livelock count), but an input collection answers from counters, and the drain
  walks only the cycle's activation results. One active component among 10⁵ idle ones with four
  inputs each: ~5–9 → ~1.3–1.6 ms per cycle (4 vCPU Xeon, December 2026, noisy shared box).
  O(active) would need components to report readiness to the mesh, which is not done.
- The drain resolves each activated component through the cycle's ready list, so a component an
  `AfterCycle` hook removes from the mesh is still drained for the cycle it activated in. Removing
  components mid-run is not supported (pipes into it dangle).
- **Fan-in is linear.** Each delivery appends to the destination port's signal group
  (`port.putSignals` → `signal.Group.With`), which is amortized O(1) per signal: it appends in
  place at the tip of a shared array instead of copying the group. The same holds for an
  activation that emits signals one `PutPayloads` call at a time. Guarded by
  `BenchmarkMeshRun/fan-in` (swept to 10⁵) and `BenchmarkPortPutOneByOne`.
  10⁴ sources into one port: 261 → 14.5 ms and 411 → 2.8 MB per run; 10⁵: 0.24 s, 31 MB (4 vCPU
  Xeon, December 2026). Before, 10⁵ took tens of seconds and ~38 GB of allocation.
- **Long runs are memory-bound, not time-bound.** Per-cycle cost stays flat (~10³–10⁴ cycles/s
  depending on width). `RuntimeInfo.Cycles` keeps an `ActivationResult` for every component with
  input in every retained cycle (~100 B × components × cycles), although the loop only reads
  `Cycles.Last()`. The default history limit of 1000 cycles caps that at ~100 KB per component.
  With `WithUnlimitedCyclesHistory` nothing is freed during `Run`: 100 components × 10⁵ cycles
  already holds ~1 GiB in a dense mesh. Rule of thumb there: keep components × cycles per `Run`
  under ~10⁸ on 16 GiB.

## Component state

`component.State` (values map plus optional store, one field on Component) persists across cycles and `Run`s. Only `ResetState()` or
`WithInitialState` resets it. It needs no locks: a component activates at most once per cycle, in
one goroutine.

API: `Has`, `Get`, `GetOrDefault`, `Set`, `SetIfAbsent`, `Upsert` (creates if missing), `Update`
(only if present), `UpdateAndGet`, `Delete`, `All` (key order), and the generic `GetTyped[T](key)` (error on a missing
key or wrong type). There is deliberately no panicking `Must` twin — return the error from the
activation function.

State store (`component/statestore.go`, contract in `statestore/`): opt-in write-back, set by
`component.WithStateStore` / `SetStateStore`, per component only: the store is a component
concern, and the mesh has no store API. `ResetState` marks the backend (`resetPending`): the next
load replaces the stored keys instead of loading them, the next commit clears the mark, and a
rollback drops it. `activate` loads before BeforeActivation, once per scope (reload
after a move to another mesh; keys missing from the store are saved at load; failure →
`ActivationCodeStateFailed`, function skipped), and `stateBackend.settle` runs after AfterActivation:
commit on OK/waiting with `context.WithoutCancel`, roll back otherwise or on a failed save.
`runActivationFunc` restores the encoded state between retry attempts, keeping the Go values of
keys that still hold their snapshot value. `State` holds a `volatile` map (live working copy) and a `stateBackend`: `volatileBackend` (default, also set by `statestore.Noop{}`) does nothing and encodes nothing; `*stateSync` writes back to a store.
