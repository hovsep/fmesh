package cycle

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/hovsep/fmesh/component"
)

func TestCycle_OwnMetadata(t *testing.T) {
	c := New()
	c.Meta().Set("k", "v")
	c.Meta().Set("s", 1.0)
	assert.True(t, c.Meta().ValueIs("k", "v"))
	assert.True(t, c.Meta().ValueIs("s", 1.0))
}

func TestCycle_AllActivatedAreWaiting_NothingActivated(t *testing.T) {
	// An idle cycle is not a stalled one: no activation means no waiting.
	assert.False(t, New().AllActivatedAreWaiting())
}

func TestCycle_AllActivatedAreWaiting(t *testing.T) {
	waiting := component.NewActivationResult("a", component.ActivationCodeWaitingForInputsKeep)
	idle := component.NewActivationResult("b", component.ActivationCodeNoInput)
	ok := component.NewActivationResult("c", component.ActivationCodeOK)

	// A component without input did not activate, so it does not count against waiting.
	assert.True(t, New().AddActivationResults(waiting, idle).AllActivatedAreWaiting())
	assert.False(t, New().AddActivationResults(waiting, ok).AllActivatedAreWaiting())
}

func TestGroup_OwnMeta(t *testing.T) {
	g := NewGroup()
	g.Meta().Set("s", 2.0)
	assert.True(t, g.Meta().ValueIs("s", 2.0))
}
