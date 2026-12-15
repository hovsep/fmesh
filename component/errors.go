package component

import (
	"errors"
	"fmt"
)

// Waiting sentinels are control flow, not failures. Waiting does not hold back
// outputs: what the activation wrote is flushed in that cycle's drain.
var (
	// ErrWaitingForInputs is the sentinel both waiting modes wrap; test for it
	// with errors.Is. Returned directly it means ErrWaitDroppingInputs.
	ErrWaitingForInputs = errors.New("component is waiting for some inputs")

	// ErrWaitDroppingInputs suspends the component and discards the input
	// signals that arrived this cycle, for partial input worthless on its own.
	ErrWaitDroppingInputs = fmt.Errorf("%w: dropping the signals received this cycle", ErrWaitingForInputs)

	// ErrWaitKeepingInputs suspends the component and keeps its input signals
	// for the next cycle, for a component accumulating inputs such as a join.
	ErrWaitKeepingInputs = fmt.Errorf("%w: keeping the signals for the next cycle", ErrWaitingForInputs)
)

// ErrAlreadyInMesh is returned when a component that belongs to a mesh is added
// to another one. A component belongs to one mesh at a time.
var ErrAlreadyInMesh = errors.New("component already belongs to a mesh")

// HookError is how a failing BeforeActivation or AfterActivation hook shows up
// in an activation result's errors: it says where, the result code says what.
// A panicking hook gives a HookError wrapping a *PanicError.
type HookError struct {
	// Hook is the hook group that failed: "beforeActivation" or "afterActivation".
	Hook string

	// Err is what the hook returned, or the *PanicError of its panic.
	Err error
}

// Error implements error.
func (e *HookError) Error() string {
	return e.Hook + " hook failed: " + e.Err.Error()
}

// Unwrap returns the hook's own error.
func (e *HookError) Unwrap() error {
	return e.Err
}
