package component

import "errors"

// ActivationResult is how one component's activation in one cycle ended.
type ActivationResult struct {
	componentName    string
	code             ActivationResultCode
	activationErrors []error // the activation function's errors plus any *HookError
}

// ActivationResultCode tells how an activation ended, or why it did not run. It
// says what happened, not where: a failing hook's error is a *HookError.
type ActivationResultCode int

func (a ActivationResultCode) String() string {
	switch a {
	case ActivationCodeUndefined:
		return "Undefined"
	case ActivationCodeOK:
		return "Success"
	case ActivationCodeNoInput:
		return "No input"
	case ActivationCodeFailed:
		return "Failed"
	case ActivationCodePanicked:
		return "Finished with panic"
	case ActivationCodeWaitingForInputsClear:
		return "Waiting for input (clear)"
	case ActivationCodeWaitingForInputsKeep:
		return "Waiting for input (keep)"
	default:
		return "Unknown code"
	}
}

const (
	// ActivationCodeUndefined is the zero value: no code has been set.
	ActivationCodeUndefined ActivationResultCode = iota

	// ActivationCodeOK means the component activated without errors.
	ActivationCodeOK

	// ActivationCodeNoInput means the component did not activate: it had no input.
	ActivationCodeNoInput

	// ActivationCodeFailed means the activation function returned an error or a
	// hook failed.
	ActivationCodeFailed

	// ActivationCodePanicked means the activation function or a hook panicked.
	ActivationCodePanicked

	// ActivationCodeWaitingForInputsClear means the component waits and drops its
	// inputs (ErrWaitDroppingInputs).
	ActivationCodeWaitingForInputsClear

	// ActivationCodeWaitingForInputsKeep means the component waits and keeps its
	// inputs (ErrWaitKeepingInputs).
	ActivationCodeWaitingForInputsKeep
)

// NewActivationResult creates the result of one activation of the named component.
func NewActivationResult(componentName string, code ActivationResultCode, errs ...error) *ActivationResult {
	return &ActivationResult{
		componentName:    componentName,
		code:             code,
		activationErrors: errs,
	}
}

// ComponentName returns the name of the component this activation result belongs to.
func (ar *ActivationResult) ComponentName() string {
	return ar.componentName
}

// Activated reports whether the activation ran: every code but NoInput and Undefined.
func (ar *ActivationResult) Activated() bool {
	return ar.code != ActivationCodeNoInput && ar.code != ActivationCodeUndefined
}

// Err returns all accumulated activation errors joined into one, or nil if there are none.
func (ar *ActivationResult) Err() error {
	return errors.Join(ar.activationErrors...)
}

// Errors returns all accumulated activation errors.
func (ar *ActivationResult) Errors() []error {
	return ar.activationErrors
}

// Code returns the activation result code.
func (ar *ActivationResult) Code() ActivationResultCode {
	return ar.code
}

// IsError returns true when an activation result failed without a panic.
func (ar *ActivationResult) IsError() bool {
	return ar.code == ActivationCodeFailed && len(ar.activationErrors) > 0
}

// IsPanic returns true when an activation result is derived from panic.
func (ar *ActivationResult) IsPanic() bool {
	return ar.code == ActivationCodePanicked && len(ar.activationErrors) > 0
}

// IsWaiting reports whether the component was waiting for inputs, in either mode.
func (ar *ActivationResult) IsWaiting() bool {
	return ar.code == ActivationCodeWaitingForInputsClear || ar.code == ActivationCodeWaitingForInputsKeep
}

// KeepsInputs reports whether the component is waiting and keeping its inputs for the next cycle.
func (ar *ActivationResult) KeepsInputs() bool {
	return ar.code == ActivationCodeWaitingForInputsKeep
}

// newResult does not call NewActivationResult: the extra inlining level grows
// the activation frames enough to force a stack copy on every activation goroutine.
func (c *Component) newResult(code ActivationResultCode, errs ...error) *ActivationResult {
	return &ActivationResult{componentName: c.name, code: code, activationErrors: errs}
}

func waitingCode(err error) ActivationResultCode {
	if errors.Is(err, ErrWaitKeepingInputs) {
		return ActivationCodeWaitingForInputsKeep
	}
	return ActivationCodeWaitingForInputsClear
}
