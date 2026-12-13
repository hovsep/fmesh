package fmesh

import (
	"time"

	"github.com/hovsep/fmesh/cycle"
)

// RuntimeInfo contains information about mesh execution.
type RuntimeInfo struct {
	Cycles    *cycle.Group
	StartedAt time.Time
	StoppedAt time.Time
}

// newRuntimeInfo returns a runtime info whose Cycles retain at most
// historyLimit cycles (0 means unlimited).
func newRuntimeInfo(historyLimit int) *RuntimeInfo {
	return &RuntimeInfo{
		Cycles: cycle.NewGroup().SetLenLimit(historyLimit),
	}
}

// markStarted records the start time once.
func (r *RuntimeInfo) markStarted() {
	if r.StartedAt.IsZero() {
		r.StartedAt = time.Now()
	}
}

// markStopped records the stop time once.
func (r *RuntimeInfo) markStopped() {
	if r.StoppedAt.IsZero() {
		r.StoppedAt = time.Now()
	}
}

// Duration returns how long the run took, or has taken so far.
func (r *RuntimeInfo) Duration() time.Duration {
	if r.StartedAt.IsZero() {
		return 0
	}
	if r.StoppedAt.IsZero() {
		return time.Since(r.StartedAt)
	}

	return r.StoppedAt.Sub(r.StartedAt)
}
