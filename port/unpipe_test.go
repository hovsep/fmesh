package port

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPort_Unpipe(t *testing.T) {
	ctx := context.Background()

	t.Run("removes the pipe from both ends and stops delivery", func(t *testing.T) {
		out, in1, in2 := mustOutputPort(t, "out"), mustInputPort(t, "in1"), mustInputPort(t, "in2")
		require.NoError(t, out.PipeTo(in1, in2))

		require.NoError(t, out.Unpipe(in1))
		assert.Equal(t, []*Port{in2}, slices.Collect(out.Pipes().All()))
		assert.True(t, in1.Pipes().IsEmpty())

		require.NoError(t, out.PutPayloads(1))
		require.NoError(t, out.Flush(ctx))
		assert.False(t, in1.HasSignals())
		assert.True(t, in2.HasSignals())
	})

	t.Run("removes one pipe per destination named", func(t *testing.T) {
		out, in := mustOutputPort(t, "out"), mustInputPort(t, "in")
		require.NoError(t, out.PipeTo(in, in, in))

		require.NoError(t, out.Unpipe(in))
		assert.Equal(t, 2, out.Pipes().Len())
		assert.Equal(t, 2, in.Pipes().Len())

		require.NoError(t, out.Unpipe(in, in))
		assert.True(t, out.Pipes().IsEmpty())
		assert.True(t, in.Pipes().IsEmpty())
	})

	t.Run("a missing pipe removes nothing", func(t *testing.T) {
		out, in, stranger := mustOutputPort(t, "out"), mustInputPort(t, "in"), mustInputPort(t, "stranger")
		require.NoError(t, out.PipeTo(in))

		err := out.Unpipe(in, stranger)
		require.ErrorIs(t, err, ErrNotPiped)
		require.ErrorContains(t, err, "stranger")
		assert.Equal(t, 1, out.Pipes().Len(), "nothing is removed when one destination fails")

		require.ErrorIs(t, out.Unpipe(in, in), ErrNotPiped, "one pipe cannot be removed twice")
		assert.Equal(t, 1, out.Pipes().Len())
	})

	t.Run("checks direction and nil like PipeTo", func(t *testing.T) {
		out, in := mustOutputPort(t, "out"), mustInputPort(t, "in")
		require.ErrorIs(t, in.Unpipe(out), ErrInvalidPipeDirection)
		require.ErrorIs(t, out.Unpipe(nil), ErrNilPort)
	})

	t.Run("hooks observe each removal, outbound first", func(t *testing.T) {
		var log []string
		out := mustOutputPort(t, "out")
		in := mustInputPort(t, "in")
		require.NoError(t, out.SetupHooks(func(h *Hooks) {
			h.OnOutboundUnpipe(func(_ context.Context, c *OutboundPipeContext) error {
				log = append(log, "out:"+c.SourcePort.Name()+"->"+c.DestinationPort.Name())
				return nil
			})
		}))
		require.NoError(t, in.SetupHooks(func(h *Hooks) {
			h.OnInboundUnpipe(func(_ context.Context, c *InboundPipeContext) error {
				log = append(log, "in:"+c.SourcePort.Name()+"->"+c.DestinationPort.Name())
				assert.True(t, c.DestinationPort.Pipes().IsEmpty(), "the pipe is gone when the hook runs")
				return nil
			})
		}))
		require.NoError(t, out.PipeTo(in))
		require.NoError(t, out.Unpipe(in))
		assert.Equal(t, []string{"out:out->in", "in:out->in"}, log)
	})

	t.Run("a failing hook is reported and the pipe stays removed", func(t *testing.T) {
		out, in := mustOutputPort(t, "out"), mustInputPort(t, "in")
		boom := errors.New("boom")
		require.NoError(t, out.SetupHooks(func(h *Hooks) {
			h.OnOutboundUnpipe(func(context.Context, *OutboundPipeContext) error { return boom })
		}))
		require.NoError(t, out.PipeTo(in))

		require.ErrorIs(t, out.Unpipe(in), boom)
		assert.True(t, out.Pipes().IsEmpty())
		assert.True(t, in.Pipes().IsEmpty())
	})

	t.Run("a hook that unpipes again does not break the call", func(t *testing.T) {
		out, x, y := mustOutputPort(t, "out"), mustInputPort(t, "x"), mustInputPort(t, "y")
		require.NoError(t, out.PipeTo(x, y))
		var again error
		require.NoError(t, x.SetupHooks(func(h *Hooks) {
			h.OnInboundUnpipe(func(context.Context, *InboundPipeContext) error {
				again = out.Unpipe(y)
				return nil
			})
		}))

		require.NoError(t, out.Unpipe(x, y))
		require.ErrorIs(t, again, ErrNotPiped, "y is already gone when the hook runs")
		assert.True(t, out.Pipes().IsEmpty())
		assert.True(t, x.Pipes().IsEmpty())
		assert.True(t, y.Pipes().IsEmpty())
	})
}

func TestMultiUnpipe(t *testing.T) {
	out, a, b := mustOutputPort(t, "out"), mustInputPort(t, "a"), mustInputPort(t, "b")
	require.NoError(t, MultiPipe(Pipe{From: out, To: a}, Pipe{From: out, To: b}))

	require.NoError(t, MultiUnpipe(Pipe{From: out, To: a}))
	assert.Equal(t, []*Port{b}, slices.Collect(out.Pipes().All()))

	err := MultiUnpipe(Pipe{From: out, To: b}, Pipe{From: out, To: a})
	require.ErrorIs(t, err, ErrNotPiped)
	require.ErrorContains(t, err, "unpiping out -> a")
	assert.True(t, out.Pipes().IsEmpty(), "pipes before the failing one stay removed")

	require.ErrorContains(t, MultiUnpipe(Pipe{From: out}), "cannot unpipe: out -> <missing port>")
}

func TestPort_UnpipeAll(t *testing.T) {
	t.Run("removes every pipe of each pair and leaves the rest", func(t *testing.T) {
		out, a, b := mustOutputPort(t, "out"), mustInputPort(t, "a"), mustInputPort(t, "b")
		require.NoError(t, out.PipeTo(a, b, a, a))

		var unpiped []string
		require.NoError(t, out.SetupHooks(func(h *Hooks) {
			h.OnOutboundUnpipe(func(_ context.Context, c *OutboundPipeContext) error {
				unpiped = append(unpiped, c.DestinationPort.Name())
				return nil
			})
		}))

		require.NoError(t, out.UnpipeAll(a, a))
		assert.Equal(t, []*Port{b}, slices.Collect(out.Pipes().All()))
		assert.True(t, a.Pipes().IsEmpty())
		assert.Equal(t, []string{"a", "a", "a"}, unpiped, "one hook call per removed pipe")
	})

	t.Run("a destination without pipes removes nothing", func(t *testing.T) {
		out, a, stranger := mustOutputPort(t, "out"), mustInputPort(t, "a"), mustInputPort(t, "stranger")
		require.NoError(t, out.PipeTo(a, a))

		err := out.UnpipeAll(a, stranger)
		require.ErrorIs(t, err, ErrNotPiped)
		require.ErrorContains(t, err, "stranger")
		assert.Equal(t, 2, out.Pipes().Len())
	})

	t.Run("checks direction and nil like Unpipe", func(t *testing.T) {
		out, in := mustOutputPort(t, "out"), mustInputPort(t, "in")
		require.ErrorIs(t, in.UnpipeAll(out), ErrInvalidPipeDirection)
		require.ErrorIs(t, out.UnpipeAll(nil), ErrNilPort)
	})
}

func TestMultiUnpipeAll(t *testing.T) {
	out, a, b := mustOutputPort(t, "out"), mustInputPort(t, "a"), mustInputPort(t, "b")
	require.NoError(t, out.PipeTo(a, a, b))

	require.NoError(t, MultiUnpipeAll(Pipe{From: out, To: a}))
	assert.Equal(t, []*Port{b}, slices.Collect(out.Pipes().All()))

	err := MultiUnpipeAll(Pipe{From: out, To: b}, Pipe{From: out, To: a})
	require.ErrorIs(t, err, ErrNotPiped)
	require.ErrorContains(t, err, "unpiping out -> a")
	assert.True(t, out.Pipes().IsEmpty(), "pairs before the failing one stay removed")
	require.ErrorContains(t, MultiUnpipeAll(Pipe{From: out}), "cannot unpipe: out -> <missing port>")
}
