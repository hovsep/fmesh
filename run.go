package fmesh

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/cycle"
)

// Run executes the mesh, activating components until it stops (see the wiki's
// "Scheduling rules"). The context reaches every activation function, hook and
// the drain; canceling it stops the mesh at the next cycle boundary with
// ErrRunCanceled, since a running cycle is never interrupted. TimeLimit becomes
// a deadline on it. With WithInbox an idle mesh waits for the next message
// instead of stopping.
//
// A Run while another Run of the same mesh is in progress returns
// ErrAlreadyRunning at once. Between runs outputs are cleared but inputs are
// not: signals a failed run left on inputs seed the next one.
func (fm *FMesh) Run(ctx context.Context) (ri *RuntimeInfo, runErr error) {
	// Not a lock: a second caller must fail at once, because waiting from a
	// hook or an activation function of the running mesh would deadlock.
	if !fm.running.CompareAndSwap(false, true) {
		return nil, ErrAlreadyRunning
	}
	// Registered first so it runs last, after AfterRun and the runtime info reset.
	defer fm.running.Store(false)

	if err := fm.cleanUpPreviousRun(ctx); err != nil {
		return nil, err
	}

	// AfterRun gets the caller's context: once the time limit has fired, the run
	// context is done, and an AfterRun that exports or flushes would fail at once.
	callerCtx := ctx

	// After cleanUpPreviousRun starts the run clock, never before: contextError
	// tells the time limit from a caller's cancellation by the run's duration,
	// so the deadline must not fire before that duration reaches the limit.
	if fm.config.TimeLimit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, fm.config.TimeLimit)
		defer cancel()
	}

	ri = fm.runtimeInfo

	// The history now belongs to the caller: holding it here would keep a
	// discarded run's cycles alive until the next Run. A defer of its own,
	// registered before the AfterRun one so it runs after it: a panicking
	// AfterRun hook must not leave this run's history to the next Run.
	defer func() {
		fm.runtimeInfo = newRuntimeInfo(fm.config.CyclesHistoryLimit)
	}()

	defer func() {
		fm.runtimeInfo.markStopped()
		if err := fm.hooks.afterRun.TriggerAll(callerCtx, fm); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("afterRun hook failed: %w", err))
		}
	}()

	if err := fm.hooks.beforeRun.Trigger(ctx, fm); err != nil {
		return ri, fmt.Errorf("beforeRun hook failed: %w", err)
	}

	// An already-canceled context must not run a single cycle.
	if err := fm.contextError(ctx); err != nil {
		return ri, err
	}

	for {
		if stop, err := fm.runStep(ctx); stop {
			return ri, err
		}
	}
}

// runStep runs one cycle and the boundary after it: inbox delivery, the cycle,
// the stop check (or the wait on the inbox that replaces it) and the drain.
// It reports whether the run must stop, and with which error.
func (fm *FMesh) runStep(ctx context.Context) (bool, error) {
	if err := fm.deliverWaiting(ctx); err != nil {
		return true, err
	}

	if err := fm.runCycle(ctx); err != nil {
		return true, err
	}

	mustStop, stopErr := fm.mustStop(ctx)
	var msg Inbound
	if mustStop {
		if !fm.canWaitForInbox(stopErr) {
			fm.logStop(ctx, stopErr)
			return true, stopErr
		}
		m, arrived, err := fm.waitForInbox(ctx, stopErr)
		if err != nil {
			return true, err
		}
		if !arrived {
			fm.logStop(ctx, stopErr)
			return true, stopErr
		}
		msg = m
	}

	if err := fm.drainComponents(ctx); err != nil {
		return true, err
	}

	fm.livelock.takeBaseline()

	// After the drain, so the message lands at the same boundary as the ones
	// deliverWaiting reads, and after the baseline, so the livelock detector
	// sees it as progress.
	if mustStop {
		if err := fm.deliver(ctx, msg); err != nil {
			return true, err
		}
	}
	return false, nil
}

// canWaitForInbox reports whether a run that must stop with stopErr waits on the
// inbox instead. Only an idle mesh waits: one where nothing activated, or which
// is livelocked, since only input from outside can move either. A mesh at its
// cycle limit stops, because it could not run the cycle a message needs.
func (fm *FMesh) canWaitForInbox(stopErr error) bool {
	if fm.inbox == nil {
		return false
	}
	if stopErr != nil && !errors.Is(stopErr, ErrLivelockDetected) {
		return false
	}
	lastCycle := fm.runtimeInfo.Cycles.Last()
	return fm.config.CyclesLimit == 0 || lastCycle.Number() < fm.config.CyclesLimit
}

func (fm *FMesh) cleanUpPreviousRun(ctx context.Context) error {
	for c := range fm.components.All() {
		if err := c.ClearOutputs(ctx); err != nil {
			return fmt.Errorf("failed to clear outputs of component %q: %w", c.Name(), err)
		}
	}

	// New and the end of every Run leave a fresh runtime info behind.
	fm.runtimeInfo.markStarted()

	fm.livelock = newLivelockDetector(fm.components, fm.config.LivelockThreshold)
	fm.inbox = fm.config.Inbox
	return nil
}

// contextError translates a canceled context into a mesh error. A deadline is
// blamed on the time limit only once the run lasted that long, so a shorter
// deadline of the caller is reported as a cancellation.
func (fm *FMesh) contextError(ctx context.Context) error {
	err := ctx.Err()
	if err == nil {
		return nil
	}

	if errors.Is(err, context.DeadlineExceeded) &&
		fm.config.TimeLimit > 0 && fm.runtimeInfo.Duration() >= fm.config.TimeLimit {
		return ErrTimeLimitExceeded
	}

	return fmt.Errorf("%w: %w", ErrRunCanceled, err)
}

// runCycle activates every component that has input, concurrently, and records
// the cycle in runtimeInfo however it ends.
func (fm *FMesh) runCycle(ctx context.Context) (err error) {
	nextNumber := 1
	if lastCycle := fm.runtimeInfo.Cycles.Last(); lastCycle != nil {
		nextNumber = lastCycle.Number() + 1
	}
	newCycle := cycle.New().SetNumber(nextNumber)

	// Runs after the afterCycle hook, which therefore sees the cycle in its
	// CycleContext but not yet in RuntimeInfo.Cycles.
	defer fm.runtimeInfo.Cycles.Add(newCycle)

	// AfterCycle runs however the cycle ends, so it always pairs with BeforeCycle.
	defer func() {
		if hookErr := fm.hooks.afterCycle.TriggerAll(ctx, &CycleContext{FMesh: fm, Cycle: newCycle}); hookErr != nil {
			err = errors.Join(err, fmt.Errorf("failed to run cycle: afterCycle hook failed: %w", hookErr))
		}
	}()

	if err := fm.hooks.beforeCycle.Trigger(ctx, &CycleContext{FMesh: fm, Cycle: newCycle}); err != nil {
		return fmt.Errorf("failed to run cycle: beforeCycle hook failed: %w", err)
	}

	fm.logger.DebugContext(ctx, "cycle started", "cycle", newCycle.Number())

	ready, slots := fm.prepareCycle()
	fm.activate(ctx, ready, slots)

	recorded := 0
	for _, ar := range slots {
		if ar != nil {
			recorded++
		}
	}
	if recorded > 0 {
		// The slots are in component-name order, so the cycle takes them in one
		// sorted batch instead of one locked insert per activation.
		results := make([]*component.ActivationResult, 0, recorded)
		for _, ar := range slots {
			if ar != nil {
				results = append(results, ar)
			}
		}
		newCycle.AddActivationResults(results...)
	}

	return nil
}

// readyComponent is a component with input this cycle and its slot index.
type readyComponent struct {
	component *component.Component
	slot      int
}

// prepareCycle lists the components that have input and clears one result slot
// per component, reusing the previous cycle's scratch.
func (fm *FMesh) prepareCycle() ([]readyComponent, []*component.ActivationResult) {
	n := fm.components.Len()
	if cap(fm.slots) < n {
		fm.slots = make([]*component.ActivationResult, n)
	}
	slots := fm.slots[:n]
	clear(slots)

	ready := fm.ready[:0]
	i := 0
	for c := range fm.components.All() {
		// A component with nothing to read gets no worker: in a sparse mesh that
		// is most of them, and MaybeActivate would only report NoInput.
		if c.Inputs().AnyHasSignals() {
			ready = append(ready, readyComponent{component: c, slot: i})
		}
		i++
	}
	fm.ready = ready
	return ready, slots
}

// activate runs the ready components on at most MaxConcurrency goroutines and
// waits for them. Each activation writes only its own slot, so no lock is
// needed. A worker pool, because a fresh goroutine's stack growth cost more
// than a typical activation.
func (fm *FMesh) activate(ctx context.Context, ready []readyComponent, slots []*component.ActivationResult) {
	run := func(rc readyComponent) {
		ar := rc.component.MaybeActivate(ctx)
		// A missing result means "had no input": recording NoInput would fill
		// the history of a sparse mesh with noise.
		if ar.Code() != component.ActivationCodeNoInput {
			slots[rc.slot] = ar
		}
	}

	var wg sync.WaitGroup
	workers := len(ready)
	if limit := fm.config.MaxConcurrency; limit > 0 && limit < workers {
		workers = limit
	}

	// One goroutine per component: hand each its own, so a blocked activation
	// never delays another.
	if workers == len(ready) {
		for _, rc := range ready {
			wg.Go(func() { run(rc) })
		}
		wg.Wait()
		return
	}

	var next atomic.Int64
	for range workers {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(ready) {
					return
				}
				run(ready[i])
			}
		})
	}
	wg.Wait()
}

// drainComponents clears the inputs of activated components, then flushes their
// outputs, in name order so fan-in order is deterministic. Two passes, because
// a flush delivers into downstream inputs that a single pass would then clear.
func (fm *FMesh) drainComponents(ctx context.Context) error {
	activationResults := fm.runtimeInfo.Cycles.Last().ActivationResults()
	results := slices.AppendSeq(make([]*component.ActivationResult, 0, activationResults.Len()), activationResults.All())
	if err := fm.clearInputs(ctx, results); err != nil {
		return fmt.Errorf("%w: %w", ErrFailedToDrain, err)
	}

	// Waiting components are flushed too: what an activation wrote before it
	// waited is sent now, once, rather than held until a later success.
	return fm.forEachActivatedComponent(results, func(c *component.Component, _ *component.ActivationResult) error {
		if err := c.FlushOutputs(ctx); err != nil {
			return fmt.Errorf("%w: failed to flush outputs of component %q: %w", ErrFailedToDrain, c.Name(), err)
		}
		return nil
	})
}

// clearInputs clears the inputs of activated components that do not keep them.
func (fm *FMesh) clearInputs(ctx context.Context, results []*component.ActivationResult) error {
	return fm.forEachActivatedComponent(results, func(c *component.Component, activationResult *component.ActivationResult) error {
		if activationResult.KeepsInputs() {
			return nil
		}

		if err := c.ClearInputs(ctx); err != nil {
			return fmt.Errorf("failed to clear input ports: component %q: %w", c.Name(), err)
		}
		return nil
	})
}

// forEachActivatedComponent applies action to every component that activated,
// with its result, and stops at the first error. results and the ready list are
// both in name order, so the components resolve without a lookup per result.
func (fm *FMesh) forEachActivatedComponent(
	results []*component.ActivationResult,
	action func(*component.Component, *component.ActivationResult) error,
) error {
	ready := fm.ready
	for _, activationResult := range results {
		if !activationResult.Activated() {
			continue
		}
		name := activationResult.ComponentName()
		for len(ready) > 0 && ready[0].component.Name() < name {
			ready = ready[1:]
		}
		var c *component.Component
		if len(ready) > 0 && ready[0].component.Name() == name {
			c = ready[0].component
		} else if c = fm.components.ByName(name); c == nil {
			continue
		}
		if err := action(c, activationResult); err != nil {
			return err
		}
	}
	return nil
}
