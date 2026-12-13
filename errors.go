package fmesh

import (
	"errors"

	"github.com/hovsep/fmesh/internal/collection"
)

// ErrorHandlingStrategy defines the strategy for handling errors in run-time.
type ErrorHandlingStrategy int

const (
	// StopOnFirstErrorOrPanic stops the f-mesh on the first error or panic.
	StopOnFirstErrorOrPanic ErrorHandlingStrategy = iota

	// StopOnFirstPanic ignores errors but stops the f-mesh on first panic.
	StopOnFirstPanic

	// IgnoreAll allows continuing running the f-mesh regardless of how components finish their activation functions.
	IgnoreAll
)

var (
	// ErrHitAnErrorOrPanic is returned when f-mesh hit an error or panic and will be stopped.
	ErrHitAnErrorOrPanic = errors.New("f-mesh hit an error or panic and will be stopped")
	// ErrHitAPanic is returned when f-mesh hit a panic and will be stopped.
	ErrHitAPanic = errors.New("f-mesh hit a panic and will be stopped")
	// ErrUnsupportedErrorHandlingStrategy is returned by New when WithErrorHandlingStrategy gets an unknown strategy.
	ErrUnsupportedErrorHandlingStrategy = errors.New("unsupported error handling strategy")
	// ErrReachedMaxAllowedCycles is returned when the maximum number of allowed cycles is reached.
	ErrReachedMaxAllowedCycles = errors.New("reached max allowed cycles")
	// ErrTimeLimitExceeded is returned when the time limit is exceeded.
	ErrTimeLimitExceeded = errors.New("time limit exceeded")
	// ErrLivelockDetected is returned when every activated component waited and
	// no signal moved for LivelockThreshold consecutive cycles. The message names
	// the stuck components and their empty input ports.
	ErrLivelockDetected = errors.New("livelock detected")
	// ErrRunCanceled is returned when the context passed to Run is canceled or
	// hits its own deadline, wrapping the context error. The mesh time limit
	// reports ErrTimeLimitExceeded instead.
	ErrRunCanceled = errors.New("run canceled")
	// ErrFailedToDrain is returned when clearing inputs or flushing outputs
	// between cycles fails.
	ErrFailedToDrain = errors.New("failed to drain")
	// ErrNoComponents is returned when Run is called on a mesh with no components.
	ErrNoComponents = errors.New("no components found")
	// ErrInboxDeliveryFailed is returned when a message from the inbox cannot be
	// delivered: unknown component or input port, nil signals, or a failing
	// OnSignalsAdded hook. The run stops and the message is dropped.
	ErrInboxDeliveryFailed = errors.New("failed to deliver inbox message")
	// ErrAlreadyRunning is returned by Run when the mesh is already running, on
	// another goroutine or further up the same call stack.
	ErrAlreadyRunning = errors.New("mesh is already running")
	// ErrStructureLocked is returned by every call that changes a mesh's
	// structure (components, ports, pipes, hooks, state stores) from BeforeRun
	// to AfterRun, in every package. It is a guard, not synchronization: a change racing the
	// start of Run from another goroutine is still a data race.
	ErrStructureLocked = collection.ErrLocked
)
