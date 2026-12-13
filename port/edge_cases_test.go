package port

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh/signal"
)

func refusing(p *Port) *Port {
	if err := p.SetupHooks(func(h *Hooks) {
		h.OnSignalsAdded(func(context.Context, *SignalsAddedContext) error { return errors.New("refused") })
	}); err != nil {
		panic(err)
	}
	return p
}

func TestNewInput_OptionFailureNamesThePort(t *testing.T) {
	_, err := NewInput("p", func(*Port) error { return errors.New("bad option") })
	require.ErrorContains(t, err, `port "p" option failed`)
	require.ErrorContains(t, err, "bad option")
}

func TestPort_PutSignalGroups_PropagatesHookFailure(t *testing.T) {
	p := refusing(mustInput("in"))
	require.ErrorContains(t, p.PutSignalGroups(signal.NewGroup(1)), "refused")
}

func TestPort_Clear_PropagatesHookFailure(t *testing.T) {
	p := mustInput("in")
	require.NoError(t, p.SetupHooks(func(h *Hooks) {
		h.OnClear(func(context.Context, *ClearContext) error { return errors.New("sticky") })
	}))
	require.ErrorContains(t, p.Clear(context.Background()), "onClear hook failed")
}

func TestPort_PipeTo_PropagatesOutboundHookFailure(t *testing.T) {
	out := mustOutput("out")
	require.NoError(t, out.SetupHooks(func(h *Hooks) {
		h.OnOutboundPipe(func(context.Context, *OutboundPipeContext) error { return errors.New("no wiring") })
	}))
	require.ErrorContains(t, out.PipeTo(mustInput("in")), "onOutboundPipe hook failed")
}

func TestMultiForward_NamesTheFailingPair(t *testing.T) {
	src := mustOutput("src")
	require.NoError(t, src.PutSignals(signal.New(1)))

	err := MultiForward(context.Background(), Pair{From: src, To: refusing(mustInput("dst"))})
	require.ErrorContains(t, err, "forwarding")
	require.ErrorContains(t, err, "refused")
}

func TestCollection_AnyRemoveAndMetadata(t *testing.T) {
	assert.Nil(t, mustNewCollection().First())

	col := mustNewCollection(mustInput("b"), mustInput("a"))
	assert.Equal(t, "a", col.First().Name(), "name order, so the answer is stable")

	require.NoError(t, col.Remove("a"))
	assert.Nil(t, col.ByName("a"))
	assert.Equal(t, 1, col.Len())

	col.Meta().Set("k", "v")
	col.Meta().Set("s", 1.0)
	assert.True(t, col.Meta().ValueIs("k", "v"))
	assert.True(t, col.Meta().ValueIs("s", 1.0))
}

func TestGroup_OwnMetadata(t *testing.T) {
	g := newGroup()
	g.Meta().Set("k", "v").Set("s", 2.0)
	assert.True(t, g.Meta().ValueIs("k", "v"))
	assert.True(t, g.Meta().ValueIs("s", 2.0))
}

// A put the OnSignalsAdded hook refuses has already been appended into the
// spare capacity of the port's signal array. The rollback restores the older
// group, and the next put must not see or keep the refused signal.
func TestPort_PutSignals_AfterRefusedPutKeepsOnlyAcceptedSignals(t *testing.T) {
	p := mustInput("in")
	refuse := false
	require.NoError(t, p.SetupHooks(func(h *Hooks) {
		h.OnSignalsAdded(func(context.Context, *SignalsAddedContext) error {
			if refuse {
				return errors.New("refused")
			}
			return nil
		})
	}))
	require.NoError(t, p.PutPayloads(1))
	require.NoError(t, p.PutPayloads(2)) // grows the array: spare capacity from here on
	before := p.Signals()

	refuse = true
	require.Error(t, p.PutPayloads("refused"))
	refuse = false
	require.NoError(t, p.PutPayloads(3))

	assert.Equal(t, []any{1, 2, 3}, slices.Collect(p.Signals().Payloads()))
	assert.Equal(t, []any{1, 2}, slices.Collect(before.Payloads()))
}

type putCtxKey struct{}

func TestPort_PutSignalGroupsContext(t *testing.T) {
	t.Run("hook gets the context", func(t *testing.T) {
		p := mustInput("in")
		var seen any
		require.NoError(t, p.SetupHooks(func(h *Hooks) {
			h.OnSignalsAdded(func(ctx context.Context, _ *SignalsAddedContext) error {
				seen = ctx.Value(putCtxKey{})
				return nil
			})
		}))
		ctx := context.WithValue(context.Background(), putCtxKey{}, "run")
		require.NoError(t, p.PutSignalGroupsContext(ctx, signal.NewGroup(1)))
		assert.Equal(t, "run", seen)
		assert.Equal(t, []any{1}, slices.Collect(p.Signals().Payloads()))
	})

	t.Run("hook failure rolls back", func(t *testing.T) {
		p := refusing(mustInput("in"))
		require.ErrorContains(t, p.PutSignalGroupsContext(context.Background(), signal.NewGroup(1)), "refused")
		assert.False(t, p.HasSignals())
	})
}
