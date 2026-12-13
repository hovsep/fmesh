package fmesh_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/statestore"
)

// counterMesh is one component that counts its activations in State.
func counterMesh(t *testing.T, opts []fmesh.Option, compOpts ...component.Option) (*fmesh.FMesh, *component.Component) {
	t.Helper()
	fm := mustMesh(t, "app", opts...)
	c, err := component.New("counter", append([]component.Option{
		component.WithInputs("in"),
		component.WithInitialState(func(s component.State) { s.Set("n", 0) }),
		component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
			n, err := this.State().GetTyped[int]("n")
			if err != nil {
				return err
			}
			this.State().Set("n", n+1)
			return nil
		}),
	}, compOpts...)...)
	require.NoError(t, err)
	require.NoError(t, fm.AddComponents(c))
	return fm, c
}

func runOnce(t *testing.T, fm *fmesh.FMesh, c *component.Component) {
	t.Helper()
	require.NoError(t, c.InputByName("in").PutPayloads(1))
	_, err := fm.Run(context.Background())
	require.NoError(t, err)
}

func TestWithStateStore_StateOutlivesTheMesh(t *testing.T) {
	store := statestore.NewMemory()
	for want := 1; want <= 3; want++ {
		fm, c := counterMesh(t, []fmesh.Option{fmesh.WithStateStore(store)})
		require.True(t, c.HasStateStore())
		assert.Equal(t, "app/counter", c.StateScope())
		runOnce(t, fm, c)
		assert.Equal(t, want, c.State().Get("n"), "each new mesh continues where the last one stopped")
	}
	assert.Equal(t, []string{"app/counter"}, store.Scopes())
}

func TestWithStateStore_OwnStoreWins(t *testing.T) {
	meshStore, own := statestore.NewMemory(), statestore.NewMemory()
	fm, c := counterMesh(t, []fmesh.Option{fmesh.WithStateStore(meshStore)},
		component.WithStateStore(own, component.WithStateScopePrefix("own:")))
	runOnce(t, fm, c)
	assert.Empty(t, meshStore.Scopes())
	assert.Equal(t, []string{"own:app/counter"}, own.Scopes())
}

func TestWithStateStore_Nil(t *testing.T) {
	_, err := fmesh.New("app", fmesh.WithStateStore(nil))
	require.ErrorContains(t, err, "state store must not be nil")
}

func TestWithStateStore_BadOptionFailsNew(t *testing.T) {
	_, err := fmesh.New("app", fmesh.WithStateStore(statestore.NewMemory(), component.WithStateCodec(nil)))
	require.ErrorContains(t, err, "nil state codec")
}

func TestStateStore_MovedComponentWritesItsWholeState(t *testing.T) {
	store := statestore.NewMemory()
	a, c := counterMesh(t, []fmesh.Option{fmesh.WithStateStore(store)},
		component.WithInitialState(func(s component.State) {
			s.Set("n", 0)
			s.Set("name", "counter")
		}))
	runOnce(t, a, c)
	require.NoError(t, a.RemoveComponents("counter"))

	b := mustMesh(t, "b")
	require.NoError(t, b.AddComponents(c))
	runOnce(t, b, c)
	raw, err := store.Load(context.Background(), "b/counter")
	require.NoError(t, err)
	assert.Len(t, raw, 2, "the new scope gets every key, not only the changed one")
	assert.Equal(t, 2, c.State().Get("n"))
}

// ctxStore fails a Save whose context is done, like a network store would.
type ctxStore struct{ *statestore.Memory }

func (s ctxStore) Save(ctx context.Context, scope string, put map[string][]byte, del []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.Memory.Save(ctx, scope, put, del)
}

func TestStateStore_CommitSurvivesTheRunDeadline(t *testing.T) {
	store := ctxStore{statestore.NewMemory()}
	fm := mustMesh(t, "app", fmesh.WithStateStore(store), fmesh.WithTimeLimit(20*time.Millisecond),
		fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll))
	c, err := component.New("slow",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			<-ctx.Done()
			this.State().Set("done", true)
			return nil
		}))
	require.NoError(t, err)
	require.NoError(t, fm.AddComponents(c))
	require.NoError(t, c.InputByName("in").PutPayloads(1))
	_, _ = fm.Run(context.Background())
	assert.Equal(t, true, c.State().Get("done"), "finished work is kept after the deadline")
	raw, err := store.Load(context.Background(), "app/slow")
	require.NoError(t, err)
	assert.Contains(t, raw, "done")
}

func TestSetStateStore_LockedWhileRunning(t *testing.T) {
	var lockErr error
	fm, c := counterMesh(t, nil)
	require.NoError(t, fm.SetupHooks(func(h *fmesh.Hooks) {
		h.BeforeRun(func(context.Context, *fmesh.FMesh) error {
			lockErr = c.SetStateStore(statestore.NewMemory())
			return nil
		})
	}))
	runOnce(t, fm, c)
	require.ErrorIs(t, lockErr, fmesh.ErrStructureLocked)
	assert.False(t, c.HasStateStore())
}

func TestStateStore_FailureStopsTheMesh(t *testing.T) {
	store := &downStore{}
	fm, c := counterMesh(t, []fmesh.Option{fmesh.WithStateStore(store)})
	require.NoError(t, c.InputByName("in").PutPayloads(1))
	_, err := fm.Run(context.Background())
	require.ErrorIs(t, err, component.ErrStateStore, "StopOnFirstErrorOrPanic treats a state store failure as an error")
}

type downStore struct{}

func (downStore) Load(context.Context, string) (map[string][]byte, error) {
	return nil, assert.AnError
}

func (downStore) Save(context.Context, string, map[string][]byte, []string) error {
	return assert.AnError
}
