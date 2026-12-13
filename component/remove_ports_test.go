package component

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh/port"
)

func TestComponent_RemovePorts(t *testing.T) {
	noop := WithActivationFunc(func(context.Context, *Component) error { return nil })
	wired := func(t *testing.T) (*Component, *Component) {
		t.Helper()
		up := mustNew("up", noop, WithInputs("in"), WithOutputs("out", "spare"))
		down := mustNew("down", noop, WithInputs("in", "other"), WithOutputs("out"))
		require.NoError(t, up.OutputByName("out").PipeTo(down.InputByName("in"), down.InputByName("other")))
		require.NoError(t, down.OutputByName("out").PipeTo(up.InputByName("in")))
		return up, down
	}

	t.Run("RemoveInputs unpipes upstream and frees the port", func(t *testing.T) {
		up, down := wired(t)
		in := down.InputByName("in")
		require.NoError(t, in.PutPayloads(1))

		require.NoError(t, down.RemoveInputs("in"))
		assert.Nil(t, down.InputByName("in"))
		assert.Equal(t, []*port.Port{down.InputByName("other")}, slices.Collect(up.OutputByName("out").Pipes().All()))
		assert.True(t, in.Pipes().IsEmpty())
		assert.Empty(t, in.ComponentName())
		assert.True(t, in.HasSignals(), "the removed port keeps its signals")
		assert.False(t, down.Inputs().AnyHasSignals(), "the component no longer counts them")
	})

	t.Run("RemoveOutputs unpipes downstream", func(t *testing.T) {
		up, down := wired(t)
		out := up.OutputByName("out")
		require.NoError(t, up.RemoveOutputs("out"))
		assert.True(t, out.Pipes().IsEmpty())
		assert.True(t, down.InputByName("in").Pipes().IsEmpty())
		assert.True(t, down.InputByName("other").Pipes().IsEmpty())
		assert.Empty(t, out.ComponentName())
	})

	t.Run("an unknown name removes nothing", func(t *testing.T) {
		up, _ := wired(t)
		require.ErrorContains(t, up.RemoveOutputs("spare", "typo"), `cannot remove output port "typo": component "up" has no such port`)
		require.ErrorContains(t, up.RemoveInputs("out"), `component "up" has no such port`, "sides are separate")
		assert.Equal(t, 2, up.Outputs().Len())
	})

	t.Run("RemoveIndexed reverses AddIndexed", func(t *testing.T) {
		c := mustNew("c", noop, WithIndexedInputs("i", 1, 3), WithIndexedOutputs("o", 1, 2))
		require.NoError(t, c.RemoveIndexedInputs("i", 1, 2))
		require.NoError(t, c.RemoveIndexedOutputs("o", 1, 2))
		assert.Equal(t, []string{"i3"}, slices.Collect(func(yield func(string) bool) {
			for p := range c.Inputs().All() {
				yield(p.Name())
			}
		}))
		assert.True(t, c.Outputs().IsEmpty())
		require.ErrorIs(t, c.RemoveIndexedInputs("i", 3, 1), port.ErrInvalidRangeForIndexedGroup)
	})

	t.Run("Detach reverses Attach", func(t *testing.T) {
		in, err := port.NewInput("in")
		require.NoError(t, err)
		c := mustNew("c", noop)
		require.NoError(t, c.AttachInputPorts(in))
		stranger, err := port.NewInput("in")
		require.NoError(t, err)

		require.ErrorContains(t, c.DetachInputPorts(stranger), `cannot detach input port "in": component "c" does not hold it`)
		require.ErrorContains(t, c.DetachOutputPorts(nil), "<nil>")
		require.NoError(t, c.DetachInputPorts(in))
		assert.True(t, c.Inputs().IsEmpty())
		assert.Empty(t, in.ComponentName())

		other := mustNew("other", noop)
		require.NoError(t, other.AttachInputPorts(in), "a detached port can join another component")
	})

	t.Run("raw collection Remove unpipes too", func(t *testing.T) {
		up, down := wired(t)
		require.NoError(t, down.Inputs().Remove("in", "other"))
		assert.True(t, up.OutputByName("out").Pipes().IsEmpty())
	})
}
