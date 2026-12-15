package component

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

// WithActivationFunc is a component option that sets the activation function.
func WithActivationFunc(f ActivationFunc) Option {
	return func(c *Component) error {
		c.f = f
		return nil
	}
}

// MaybeActivate tries to run the activation function if all required conditions are met.
// The context is handed to the activation function and to every hook fired around it.
func (c *Component) MaybeActivate(ctx context.Context) *ActivationResult {
	if !c.Inputs().AnyHasSignals() {
		return c.newResult(ActivationCodeNoInput)
	}

	return c.activate(ctx)
}

// activate runs the activation function between its hooks. Each stage recovers
// its own panic, so every hook group fires exactly once; AfterActivation runs
// even when BeforeActivation failed.
func (c *Component) activate(ctx context.Context) *ActivationResult {
	// A failed stage before the function is still an activation: the drain
	// clears its inputs like any failed activation's, instead of letting them
	// pile up.
	result := c.beforeActivation(ctx)
	if result == nil {
		result = c.runActivationFunc(ctx)
	}

	// The IsEmpty guard keeps the context struct off the heap in the common
	// no-hook case — it escapes whether or not anything reads it.
	if !c.hooks.afterActivation.IsEmpty() {
		if err := triggerRecovering(ctx, c, c.hooks.afterActivation.TriggerAll, &ActivationContext{Component: c, Result: result}); err != nil {
			markHookFailed(result, "afterActivation", err)
		}
	}
	c.state.backend.settle(ctx, c, result)
	return result
}

// beforeActivation loads the stored state, if there is a store, then fires
// the BeforeActivation hooks. It returns the failed result that skips the
// activation function, or nil.
func (c *Component) beforeActivation(ctx context.Context) *ActivationResult {
	if err := c.state.backend.load(ctx, c); err != nil {
		return c.newResult(ActivationCodeStateFailed, err)
	}
	if err := triggerRecovering(ctx, c, c.hooks.beforeActivation.Trigger, c); err != nil {
		result := c.newResult(ActivationCodeHookFailed)
		markHookFailed(result, "beforeActivation", err)
		return result
	}
	return nil
}

// runActivationFunc runs the activation function and turns its outcome into a result.
func (c *Component) runActivationFunc(ctx context.Context) (result *ActivationResult) {
	var failures []error
	defer func() {
		if r := recover(); r != nil {
			result = c.newResult(ActivationCodePanicked, append([]error{c.panicError(r)}, failures...)...)
		}
	}()

	// State goes back to how the activation found it before each new attempt:
	// through the store's encoded snapshot with a state store, as a shallow
	// copy without one.
	var state map[string][]byte
	var plain map[string]any
	if c.attempts > 1 {
		snapshot, err := c.state.backend.snapshot(c)
		if err != nil {
			return c.newResult(ActivationCodeStateFailed, err)
		}
		state = snapshot
		if state == nil {
			plain = c.state.snapshot()
		}
	}

	for attempt := 1; ; attempt++ {
		var outputs map[*port.Port]*signal.Group
		if c.attempts > 1 {
			outputs = c.snapshotOutputs()
		}

		err := c.f(ctx, c)
		switch {
		case err == nil:
			return c.newResult(ActivationCodeOK)
		case errors.Is(err, ErrWaitingForInputs):
			return c.newResult(waitingCode(err), err)
		}

		failure := err
		if c.attempts > 1 {
			failure = fmt.Errorf("attempt %d of %d: %w", attempt, c.attempts, err)
		}
		failures = append(failures, fmt.Errorf("component returned an error: %w", failure))
		if attempt >= c.attempts || !c.shouldRetry(ctx, attempt, err) {
			return c.newResult(ActivationCodeReturnedError, failures...)
		}
		if restoreErr := c.restoreOutputs(ctx, outputs); restoreErr != nil {
			return c.newResult(ActivationCodeReturnedError,
				append(failures, fmt.Errorf("component returned an error: %w", restoreErr))...)
		}
		if state != nil {
			if restoreErr := c.state.backend.restore(c, state); restoreErr != nil {
				return c.newResult(ActivationCodeStateFailed, append(failures, restoreErr)...)
			}
		} else {
			c.state.restore(plain)
		}
	}
}

// shouldRetry reports whether a failed attempt gets another one. The context is
// checked again after retryIf, which may have waited until it was done.
func (c *Component) shouldRetry(ctx context.Context, attempt int, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	if c.retryIf != nil && !c.retryIf(ctx, attempt, err) {
		return false
	}
	return ctx.Err() == nil
}

// WithRetry is a component option that runs the activation function up to
// attempts times while it returns an error; the result lists each attempt's
// error. Panics and waiting results are not retried, and activation hooks fire
// once around all attempts. Before each new attempt, output signals are reset
// through the port (firing OnClear and OnSignalsAdded) and State is set back to
// the keys and values the activation found (without a state store a shallow
// copy: a value changed in place stays changed). Retrying stops when ctx is done; a panic keeps the errors of
// earlier attempts.
func WithRetry(attempts int) Option {
	return func(c *Component) error {
		if attempts < 1 {
			return fmt.Errorf("retry attempts must be at least 1, got %d", attempts)
		}
		c.attempts = attempts
		return nil
	}
}

// WithRetryIf is a component option that calls retry after each failed attempt
// but the last, with the 1-based attempt number and its error. Returning false
// stops retrying. retry may wait (backoff), ending the wait when ctx is done.
// New fails when WithRetry allows fewer than 2 attempts.
func WithRetryIf(retry func(ctx context.Context, attempt int, err error) bool) Option {
	return func(c *Component) error {
		if retry == nil {
			return errors.New("retry predicate must not be nil")
		}
		c.retryIf = retry
		return nil
	}
}

// snapshotOutputs keeps each output port's signal group. Groups are
// copy-on-write, so a port an attempt did not touch keeps the same group.
func (c *Component) snapshotOutputs() map[*port.Port]*signal.Group {
	outputs := make(map[*port.Port]*signal.Group, c.Outputs().Len())
	for p := range c.Outputs().All() {
		outputs[p] = p.Signals()
	}
	return outputs
}

// restoreOutputs puts back the output signals of a snapshot, touching only the
// ports a failed attempt changed.
func (c *Component) restoreOutputs(ctx context.Context, outputs map[*port.Port]*signal.Group) error {
	for p := range c.Outputs().All() {
		before := outputs[p]
		if p.Signals() == before {
			continue
		}
		if err := p.Clear(ctx); err != nil {
			return fmt.Errorf("failed to reset output port %q between attempts: %w", p.Name(), err)
		}
		if before != nil && !before.IsEmpty() {
			if err := p.PutSignalGroupsContext(ctx, before); err != nil {
				return fmt.Errorf("failed to reset output port %q between attempts: %w", p.Name(), err)
			}
		}
	}
	return nil
}

// triggerRecovering triggers a hook group, turning a panic in any hook into a
// *PanicError.
func triggerRecovering[T any](ctx context.Context, c *Component, trigger func(context.Context, T) error, arg T) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = c.panicError(r)
		}
	}()
	return trigger(ctx, arg)
}

// panicError captures a recovered value. Called from the deferred recover, the
// stack still holds the frames that panicked.
func (c *Component) panicError(r any) *PanicError {
	return &PanicError{
		ComponentName: c.Name(),
		Value:         r,
		Stack:         debug.Stack(),
	}
}

// markHookFailed records a failed hook on the result. A panicking hook marks the
// result Panicked, and a Panicked result stays Panicked, so StopOnFirstPanic
// always sees the panic.
func markHookFailed(result *ActivationResult, stage string, err error) {
	if _, panicked := errors.AsType[*PanicError](err); panicked {
		result.code = ActivationCodePanicked
	} else if result.Code() != ActivationCodePanicked {
		result.code = ActivationCodeHookFailed
	}
	result.activationErrors = append(result.activationErrors, fmt.Errorf("%s hook failed: %w", stage, err))
}
