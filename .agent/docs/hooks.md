# Hooks & plugins — extension points

Source: `hooks.go`, `component/hooks.go`, `component/activation.go`, `port/hooks.go`,
`internal/hook/hook_group.go`, `plugin.go`, `component/plugin.go`, `port/plugin.go`, `internal/plugin/registry.go`.

## The hook primitive

`hook.Group[T]` in `internal/hook` (not public API) is an ordered slice of
`func(context.Context, T) error`, run in insertion order by one of two methods:

- `Trigger(ctx, arg)` is **fail-fast** on the first error. For hooks that run before an action and
  can stop it: `BeforeRun`, `BeforeCycle`, `BeforeActivation`, `OnCreation`, `OnSignalsAdded`,
  `OnInboundPipe`, `OnOutboundPipe`.
- `TriggerAll(ctx, arg)` runs **every** hook and joins their errors. For hooks that observe
  something already done: `AfterRun`, `AfterCycle`, `AfterActivation`, `OnComponentAdded`,
  `OnComponentRemoved`, `OnSignalsDelivered`, `OnClear`, the unpipe hooks. One failing observer must not hide the event from the others
  (a plugin flushing in `AfterRun`, autowire in `OnComponentAdded`).

The choice is made at the call site rather than stored on the group: a flag field would grow every
port's seven groups and every component's three.

Each `After` hook runs even when its `Before` hook failed: `AfterRun`, `AfterCycle` and
`AfterActivation` are `finally` blocks.

Registration goes through `SetupHooks(func(*Hooks)) error` closures, or the `WithHooks` construction
option that `fmesh`, `component` and `port` each have. The `Hooks` structs' fields are unexported, so
closures are the only registration path. `SetupHooks` fails with `ErrStructureLocked` while the mesh
runs (hooks fire on the run goroutine and activations, so a registration then would race); the
`With*Hooks` options never fail.

## Context is the first argument, never a struct field

Every hook takes `context.Context` first, like an `ActivationFunc`. The event structs
(`*CycleContext`, `*ActivationContext`, the port ones) carry **data about the event**, never the
context — a context in a struct is the `containedctx` anti-pattern.

Which context a hook gets depends on what fired it:

| Fired from | Context |
|---|---|
| Anything inside `Run` — `BeforeRun`, cycles, activations, drain | the run context (with the `TimeLimit` deadline) |
| `Run`'s cleanup of the previous run's outputs (`OnClear`) | the caller's context — the `TimeLimit` deadline starts after it |
| `AfterRun` | the caller's context — after a fired time limit the run context is done |
| `component.New`, `AddComponents`/`RemoveComponents`, `PipeTo`/`Unpipe`/`UnpipeAll` | `context.Background()` — outside a run (the structure lock refuses them during one) |
| `Port.PutSignals` / `PutPayloads` | `context.Background()` — seeding is a construction-time act; a context there would put `context.Background()` in every setup line and every activation function that writes an output |

The last row is the one deliberate seam: `OnSignalsAdded` sees the run context when signals arrive
through a pipe during the drain, and `context.Background()` when a caller puts them directly.

## Three hook levels

| Level | Registration | Hooks | Argument type |
|---|---|---|---|
| Mesh | `fmesh.WithHooks(...)` or `fm.SetupHooks(...)` | `OnComponentAdded`, `OnComponentRemoved`, `BeforeRun`, `AfterRun`, `BeforeCycle`, `AfterCycle` | `*ComponentAddedContext` / `*ComponentRemovedContext` / `*FMesh` / `*CycleContext` |
| Component | `component.WithHooks(...)` or `c.SetupHooks(...)` | `OnCreation`, `BeforeActivation`, `AfterActivation` | `*Component` (first two) / `*ActivationContext` |
| Port | `port.WithHooks(...)` or `p.SetupHooks(...)` | `OnSignalsAdded`, `OnSignalsDelivered`, `OnClear`, `OnInboundPipe`, `OnOutboundPipe`, `OnInboundUnpipe`, `OnOutboundUnpipe` | per-event context structs |

## Activation hooks

- **Only two, each fired exactly once**: `BeforeActivation`, the activation function, then
  `AfterActivation`. There are no per-outcome hooks: `AfterActivation` sees every outcome and tells
  them apart by `ac.Result.Code()` (`ac` is the `*component.ActivationContext`). Do not add
  per-outcome hooks back — a second hook firing on one outcome makes hooks run twice.
- **`AfterActivation` always runs** — on success, error, panic, waiting, or a failed
  `BeforeActivation`. Treat it as a `finally` block.
- **`WithRetry` does not repeat activation hooks.** All attempts are one activation:
  `BeforeActivation` and `AfterActivation` fire once around them. The output reset between
  attempts goes through `Port.Clear` / `PutSignalGroupsContext` on purpose, so the port's `OnClear` and
  `OnSignalsAdded` hooks do fire for each changed output port. That is documented, not a bug.
- **Hook panics are recovered.** Activation hooks run on the activation goroutine, where an
  escaped panic would kill the process. Each stage (`BeforeActivation`, the function, `AfterActivation`)
  recovers its own panic, so no stage re-runs. A panicking hook re-codes the result to
  `ActivationCodePanicked` with a `*component.PanicError` (so `StopOnFirstPanic` stops on it).
- **A failing hook escalates the result, never erases it**: the code becomes `ActivationCodeFailed`
  (a `Panicked` result stays `Panicked`) and a `*component.HookError{Hook, Err}` is appended after
  the function's own errors. Codes say what happened; `HookError` says where. A waiting result
  becomes `Failed`, so the drain clears its inputs. Under `StopOnFirstErrorOrPanic` the mesh stops
  and the error surfaces from `Run`.
- A failing `BeforeActivation` skips the activation function.
- Behavior added to a component from **outside** (e.g. a plugin) goes through these two hooks.
  `component/compose.go` combinators are for a component composing its own activation function.

## Other semantics

- A failing `BeforeCycle`/`AfterCycle` hook aborts the run (wrapped inline:
  `failed to run cycle: beforeCycle hook failed: …`). A failing `BeforeCycle` skips that cycle's
  activations, and `AfterCycle` and `AfterRun` still run. A failing `OnComponentAdded` /
  `OnComponentRemoved` hook fails `AddComponents` / `RemoveComponents` but leaves every component
  added / removed, and the hook still runs for each of them. Unpipe hooks fire after every pipe of
  the call is gone; their errors are joined and the pipes stay removed.
- A failing `AfterRun` is joined to the run's error rather than replacing or being dropped by it.
- **Only the activation goroutine recovers panics.** Mesh hooks, and port hooks fired from the
  drain or from a caller's own `PutSignals`/`PipeTo`/`Clear`, run on the caller's goroutine and
  their panics propagate out of `Run` (or `AddComponents`, `PipeTo`, ...). The same port hook
  therefore panics out of `Run` from the drain but becomes a `Panicked` result when the component
  itself puts the signals during activation.
- The mesh registers **two default hooks**. Do not clear either group without re-adding the
  equivalent:
  - a `BeforeRun` hook that validates mesh structure on every run (empty mesh →
    `ErrNoComponents`; see [runtime.md](runtime.md));
  - an `AfterCycle` hook (`logActivationResults`) that logs each cycle's results, including
    panic stacks, at `slog.LevelDebug`, and skips the loop when the logger is not enabled at that
    level (the default logger discards everything). Result logging lives there so the scheduler
    has no logging code.
- Port hooks fire on every `PutSignals`/`PutPayloads`/`Clear`, including the scheduler's own drain
  forwarding and clearing. Keep them cheap and side-effect-aware. They may fire from concurrent
  activation goroutines, so they must be concurrency-safe around shared state. A failing
  `OnSignalsAdded` hook rolls the port back to its previous signals.

## Plugins

Three levels, same shape: `Name() string` + `Init(T) error`, registered with a `WithPlugins(...)`
option, queried with `HasPlugin(name)`. A duplicate name is a construction error. A plugin is
just an initialization bundle — usually it registers hooks.

**Plugins are for behavior, not views.** Something that only reads a mesh (an exporter, a report)
is a plain value, not a plugin: exporters implement `export.Exporter` from fmesh-hub's `export`
module (`Export(fm)`, `ExportCycle(fm, c)`) and get cycles from `RuntimeInfo.Cycles` or an `AfterCycle` hook. Make
something a plugin only when it must take part in the run.

| Level | Interface | Registration | `Init` receives | Query |
|---|---|---|---|---|
| Port | `port.Plugin` | `port.WithPlugins(...)` | `*Port` | `p.HasPlugin(name)` |
| Component | `component.Plugin` | `component.WithPlugins(...)` | `*Component` | `c.HasPlugin(name)` |
| Mesh | `fmesh.Plugin` | `fmesh.WithPlugins(...)` | `*FMesh` | `fm.HasPlugin(name)` |

- Storage, the duplicate check and init order are shared: every level holds an
  `internal/plugin.Registry[T]` by value (the zero value is empty and allocates nothing until the
  first `Add`, which matters for ports) and calls its `InitAll`. Only the public interfaces and the
  `WithPlugins` options (typed as each level's `Option`) live at the level itself, so the levels
  cannot drift.
- **Every level `Init`s in sorted name order**, not map order. Plugins register hooks and hooks fire
  in registration order, so init order is observable and must not vary between runs.
- **Component**: `Init` runs inside `component.New` after all other options, and may change the
  component's ports and metadata as well as its hooks. Order in `New`: options → plugin `Init`s →
  `OnCreation` hooks.
- **Port**: `Init` runs inside `port.NewInput`/`NewOutput` after all other options. The port is not
  attached yet, so `ComponentName()` is `""` in `Init`; hooks read it when they fire. One plugin
  value may initialize many ports, so per-port state must not live in the plugin.
- **Mesh**: `Init` runs inside `fmesh.New` after the options *and* after `runtimeInfo` is built, so
  a plugin sees a fully configured mesh.

**A mesh plugin cannot walk components in `Init`** — a mesh starts empty and is filled by
`AddComponents` later. To instrument components, register an `OnComponentAdded` hook and attach
component hooks to each one as it arrives. This is the intended pattern for profiling, tracing and
assertion plugins. Two consequences:

- A component is seen only **on arrival**, so ports added later (`AddInputs`/`AddOutputs`) are
  invisible to a plugin that wires or inspects ports.
- Instrumentation hooks fire from **concurrent activation goroutines**. Guard shared state, and take
  clock readings *outside* the plugin's own lock — timing inside the critical section charges each
  component for everyone else's contention.

## Ready-made plugins (fmesh-hub)

Plugins built on the pattern above live in
[fmesh-hub](https://github.com/hovsep/fmesh-hub) under `plugins/<name>/`, each its own module. They
import `fmesh`, so `fmesh` can never import them: fmesh's own tests use a small test plugin instead
(`integration_tests/leaks`).

| Plugin | What it does |
|---|---|
| `plugins/autowire` — mesh options `autowire.WithPrefixed(prefix)` / `WithBroadcast(name)` / `WithBroadcastAs(out, in)` / `WithRule(name, fn)` | Pipes ports by naming convention, in both directions on every arrival, so `AddComponents` order does not matter. Each option adds its own plugin, named `autowire.PluginPrefix + ...`. |
| `plugins/profiler` — `profiler.New(modes...)` | Mesh-centric measurement: run/cycle/activation timing, per-pipe throughput, per-cycle timeline. Every number is mesh-attributable; it measures nothing process-wide. |
| `plugins/cron` — `cron.WithSchedules(...)` | Runs jobs on a cycle schedule (every N-th cycle, given cycles, a predicate), in `BeforeCycle` by default. |
| `plugins/typecheck` — port option `typecheck.WithType[T]()` | A **port** plugin: an `OnSignalsAdded` hook that rejects (rolls back) payloads of the wrong type. |
