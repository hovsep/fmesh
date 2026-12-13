package component

import (
	"context"
	"encoding/gob"
	"errors"
	"testing"

	"github.com/hovsep/fmesh/signal"
	"github.com/hovsep/fmesh/statestore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type totals struct {
	Sum   int
	Count int
}

// Gob needs every non-basic type registered; tests in this file share these.
var _ = func() bool {
	gob.Register(totals{})
	gob.Register(map[string]int{})
	return true
}()

// failingStore wraps a Memory store and fails on demand.
type failingStore struct {
	*statestore.Memory
	loadErr, saveErr error
	saves            int
}

func (f *failingStore) Load(ctx context.Context, scope string) (map[string][]byte, error) {
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	return f.Memory.Load(ctx, scope)
}

func (f *failingStore) Save(ctx context.Context, scope string, put map[string][]byte, del []string) error {
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	return f.Memory.Save(ctx, scope, put, del)
}

func newFailingStore() *failingStore { return &failingStore{Memory: statestore.NewMemory()} }

// stored decodes what the store holds for scope.
func stored(t *testing.T, s statestore.Store, scope string) map[string]any {
	t.Helper()
	raw, err := s.Load(context.Background(), scope)
	require.NoError(t, err)
	out := map[string]any{}
	for k, b := range raw {
		v, err := statestore.Gob().Unmarshal(b)
		require.NoError(t, err)
		out[k] = v
	}
	return out
}

// counter increments "count" once per activation and fails when told to.
func counter(t *testing.T, store statestore.Store, opts ...Option) *Component {
	t.Helper()
	c := mustNew("counter", append([]Option{
		WithInputs("in"),
		WithInitialState(func(s State) { s.Set("count", 0) }),
		WithStateStore(store),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			this.State().Set("count", this.State().Get("count").(int)+1)
			if p, _ := this.InputByName("in").Signals().FirstAs[string](); p == "fail" {
				return errors.New("boom")
			}
			if p, _ := this.InputByName("in").Signals().FirstAs[string](); p == "panic" {
				panic("boom")
			}
			return nil
		}),
	}, opts...)...)
	return c
}

func activate(t *testing.T, c *Component, input string) *ActivationResult {
	t.Helper()
	in := c.InputByName("in")
	require.NoError(t, in.Clear(context.Background()))
	require.NoError(t, in.PutSignals(signal.New(input)))
	return c.MaybeActivate(context.Background())
}

func TestStateStore_CommitAndContinue(t *testing.T) {
	store := statestore.NewMemory()
	c := counter(t, store)
	require.True(t, c.HasStateStore())
	assert.Equal(t, "/counter", c.StateScope(), "no mesh yet")

	assert.Equal(t, ActivationCodeOK, activate(t, c, "ok").Code())
	assert.Equal(t, ActivationCodeOK, activate(t, c, "ok").Code())
	assert.Equal(t, map[string]any{"count": 2}, stored(t, store, "/counter"))

	// A fresh component on the same store continues: stored values win over
	// WithInitialState.
	again := counter(t, store)
	assert.Equal(t, 0, again.State().Get("count"), "loaded lazily, at the first activation")
	activate(t, again, "ok")
	assert.Equal(t, 3, again.State().Get("count"))
	assert.Equal(t, map[string]any{"count": 3}, stored(t, store, "/counter"))
}

// tally adds one to "n", starting from zero when the key is missing (after
// ResetState), and fails on "fail".
func tally(store statestore.Store) *Component {
	return mustNew("tally",
		WithInputs("in"),
		WithStateStore(store),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			n, _ := this.State().GetOrDefault("n", 0).(int)
			this.State().Set("n", n+1)
			if p, _ := this.InputByName("in").Signals().FirstAs[string](); p == "fail" {
				return errors.New("boom")
			}
			return nil
		}))
}

func TestStateStore_ResetStateAfterALoad(t *testing.T) {
	store := statestore.NewMemory()
	c := tally(store)
	c.State().Set("extra", "x")
	activate(t, c, "ok")
	activate(t, c, "ok")
	assert.Equal(t, map[string]any{"n": 2, "extra": "x"}, stored(t, store, "/tally"))

	c.ResetState()
	activate(t, c, "ok")
	assert.Equal(t, map[string]any{"n": 1}, stored(t, store, "/tally"), "the commit deletes the keys the reset removed")
}

func TestStateStore_ResetStateBeforeTheFirstLoad(t *testing.T) {
	store := statestore.NewMemory()
	first := tally(store)
	first.State().Set("extra", "x")
	activate(t, first, "ok")
	activate(t, first, "ok")

	// A new process: the component has not loaded its scope yet.
	again := tally(store)
	again.ResetState()
	activate(t, again, "ok")
	assert.Equal(t, 1, again.State().Get("n"), "the load does not bring the stored values back")
	assert.False(t, again.State().Has("extra"))
	assert.Equal(t, map[string]any{"n": 1}, stored(t, store, "/tally"))
}

func TestStateStore_ResetStateBeforeTheFirstLoadThenFailure(t *testing.T) {
	store := statestore.NewMemory()
	first := tally(store)
	activate(t, first, "ok")
	activate(t, first, "ok")

	again := tally(store)
	again.ResetState()
	assert.Equal(t, ActivationCodeReturnedError, activate(t, again, "fail").Code())
	assert.False(t, again.State().Has("n"), "rolled back to the reset state, which the load saved")
	assert.Empty(t, stored(t, store, "/tally"))
}

func TestStateStore_ResetStateUndoneByARollback(t *testing.T) {
	store := statestore.NewMemory()
	c := tally(store)
	activate(t, c, "ok")
	activate(t, c, "ok")

	c.ResetState()
	assert.Equal(t, ActivationCodeReturnedError, activate(t, c, "fail").Code())
	assert.Equal(t, 2, c.State().Get("n"), "a rollback drops the reset like any change since the last commit")
	activate(t, c, "ok")
	assert.Equal(t, map[string]any{"n": 3}, stored(t, store, "/tally"))
}

func TestStateStore_SavesOnlyChanges(t *testing.T) {
	store := newFailingStore()
	c := mustNew("c", WithInputs("in"), WithStateStore(store),
		WithInitialState(func(s State) {
			s.Set("fixed", "x")
			s.Set("tally", map[string]int{"a": 1, "b": 2, "c": 3})
		}),
		WithActivationFunc(func(_ context.Context, this *Component) error { return nil }))

	activate(t, c, "ok")
	activate(t, c, "ok")
	assert.Equal(t, 1, store.saves, "defaults are saved once, at the first load; a map gob may encode in another order counts as unchanged")

	// An in-place change, with no Set, is still a change.
	c.State().Get("tally").(map[string]int)["a"] = 10
	activate(t, c, "ok")
	assert.Equal(t, 2, store.saves)
	assert.Equal(t, map[string]int{"a": 10, "b": 2, "c": 3}, stored(t, store, "/c")["tally"])

	c.State().Delete("fixed")
	activate(t, c, "ok")
	assert.NotContains(t, stored(t, store, "/c"), "fixed", "a deleted key is deleted from the store")
}

func TestStateStore_RollbackOnFailure(t *testing.T) {
	for _, input := range []string{"fail", "panic"} {
		t.Run(input, func(t *testing.T) {
			store := statestore.NewMemory()
			c := counter(t, store)
			activate(t, c, "ok")

			res := activate(t, c, input)
			assert.True(t, res.IsError() || res.IsPanic())
			assert.Equal(t, 1, c.State().Get("count"), "the failed activation's change is undone")
			assert.Equal(t, map[string]any{"count": 1}, stored(t, store, "/counter"))
		})
	}
}

func TestStateStore_RollbackOnHookFailure(t *testing.T) {
	store := statestore.NewMemory()
	c := counter(t, store, WithHooks(func(h *Hooks) {
		h.AfterActivation(func(context.Context, *ActivationContext) error { return errors.New("hook") })
	}))
	res := activate(t, c, "ok")
	assert.Equal(t, ActivationCodeHookFailed, res.Code())
	assert.Equal(t, 0, c.State().Get("count"))
	assert.Equal(t, map[string]any{"count": 0}, stored(t, store, "/counter"), "only the default, saved at load")
}

func TestStateStore_WaitingCommits(t *testing.T) {
	store := statestore.NewMemory()
	c := mustNew("w", WithInputs("in"), WithStateStore(store),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			this.State().Set("seen", true)
			return ErrWaitKeepingInputs
		}))
	res := activate(t, c, "x")
	assert.True(t, res.KeepsInputs())
	assert.Equal(t, map[string]any{"seen": true}, stored(t, store, "/w"))
}

func TestStateStore_LoadFailure(t *testing.T) {
	store := newFailingStore()
	store.loadErr = errors.New("store down")
	ran := false
	c := mustNew("c", WithInputs("in"), WithStateStore(store),
		WithActivationFunc(func(_ context.Context, this *Component) error { ran = true; return nil }))

	res := activate(t, c, "x")
	assert.Equal(t, ActivationCodeStateFailed, res.Code())
	assert.True(t, res.IsError())
	require.ErrorIs(t, res.Err(), ErrStateStore)
	require.ErrorContains(t, res.Err(), "load /c: store down")
	assert.False(t, ran, "the activation function is skipped")

	// The load is retried on the next activation.
	store.loadErr = nil
	assert.Equal(t, ActivationCodeOK, activate(t, c, "x").Code())
	assert.True(t, ran)
}

func TestStateStore_DecodeFailureLeavesStateUntouched(t *testing.T) {
	store := statestore.NewMemory()
	require.NoError(t, store.Save(context.Background(), "/c", map[string][]byte{"a": []byte("not gob")}, nil))
	c := mustNew("c", WithInputs("in"), WithStateStore(store),
		WithInitialState(func(s State) { s.Set("a", 1) }),
		WithActivationFunc(func(context.Context, *Component) error { return nil }))
	res := activate(t, c, "x")
	assert.Equal(t, ActivationCodeStateFailed, res.Code())
	require.ErrorContains(t, res.Err(), `decode key "a" of /c`)
	assert.Equal(t, 1, c.State().Get("a"))
}

func TestStateStore_SaveFailureRollsBack(t *testing.T) {
	store := newFailingStore()
	c := counter(t, store)
	activate(t, c, "ok")

	store.saveErr = errors.New("disk full")
	res := activate(t, c, "ok")
	assert.Equal(t, ActivationCodeStateFailed, res.Code())
	require.ErrorContains(t, res.Err(), "save /counter: disk full")
	assert.Equal(t, 1, c.State().Get("count"), "memory never runs ahead of the store")
}

func TestStateStore_EncodeFailure(t *testing.T) {
	store := statestore.NewMemory()
	c := mustNew("c", WithInputs("in"), WithStateStore(store),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			this.State().Set("fn", func() {})
			return nil
		}))
	res := activate(t, c, "x")
	assert.Equal(t, ActivationCodeStateFailed, res.Code())
	require.ErrorContains(t, res.Err(), `encode key "fn" of /c`)
	assert.False(t, c.State().Has("fn"), "rolled back")
}

func TestStateStore_PanickingCodec(t *testing.T) {
	c := mustNew("c", WithInputs("in"), WithStateStore(statestore.NewMemory(), WithStateCodec(panicCodec{})),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			this.State().Set("k", 1)
			return nil
		}))
	res := activate(t, c, "x")
	assert.Equal(t, ActivationCodeStateFailed, res.Code())
	require.ErrorContains(t, res.Err(), "commit /c")
}

type panicCodec struct{}

func (panicCodec) Marshal(any) ([]byte, error)   { panic("codec") }
func (panicCodec) Unmarshal([]byte) (any, error) { panic("codec") }

func TestStateStore_RetryRestoresStateBetweenAttempts(t *testing.T) {
	store := statestore.NewMemory()
	var seen []int
	c := mustNew("r", WithInputs("in"), WithStateStore(store), WithRetry(3),
		WithInitialState(func(s State) { s.Set("n", 0) }),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			seen = append(seen, this.State().Get("n").(int))
			this.State().Set("n", this.State().Get("n").(int)+1)
			if len(seen) < 3 {
				return errors.New("transient")
			}
			return nil
		}))
	assert.Equal(t, ActivationCodeOK, activate(t, c, "x").Code())
	assert.Equal(t, []int{0, 0, 0}, seen, "every attempt starts from the same state")
	assert.Equal(t, map[string]any{"n": 1}, stored(t, store, "/r"))
}

func TestStateStore_RetryKeepsGoTypesOfUntouchedKeys(t *testing.T) {
	store := statestore.NewMemory()
	attempts := 0
	c := mustNew("r", WithInputs("in"), WithRetry(2),
		WithStateStore(store, WithStateCodec(statestore.JSON())),
		WithInitialState(func(s State) {
			s.Set("n", 0)
			s.Set("seen", 0)
		}),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			attempts++
			this.State().Set("seen", attempts)
			if _, err := this.State().GetTyped[int]("n"); err != nil {
				return err
			}
			if attempts == 1 {
				return errors.New("transient")
			}
			return nil
		}))
	res := activate(t, c, "x")
	require.Equal(t, ActivationCodeOK, res.Code(), "attempt 2 still finds an int: %v", res.Err())
	assert.Equal(t, 2, attempts)
}

func TestStateStore_ScopePrefixAndCodec(t *testing.T) {
	store := statestore.NewMemory()
	c := mustNew("c", WithInputs("in"), WithStateStore(store, WithStateScopePrefix("app1:")),
		WithActivationFunc(func(_ context.Context, this *Component) error {
			this.State().Set("k", totals{Sum: 3, Count: 2})
			return nil
		}))
	assert.Equal(t, "app1:/c", c.StateScope())
	activate(t, c, "x")
	assert.Equal(t, []string{"app1:/c"}, store.Scopes())
	assert.Equal(t, totals{Sum: 3, Count: 2}, stored(t, store, "app1:/c")["k"])
}

func TestStateStore_Options(t *testing.T) {
	_, err := New("c", WithStateStore(nil))
	require.ErrorContains(t, err, "nil state store")
	_, err = New("c", WithStateStore(statestore.NewMemory(), WithStateCodec(nil)))
	require.ErrorContains(t, err, "nil state codec")

	plain := mustNew("plain")
	assert.False(t, plain.HasStateStore())
	assert.Empty(t, plain.StateScope())
}

func TestStateStore_NoStoreKeepsFailedChanges(t *testing.T) {
	c := mustNew("c", WithInputs("in"), WithActivationFunc(func(_ context.Context, this *Component) error {
		this.State().Set("k", 1)
		return errors.New("boom")
	}))
	activate(t, c, "x")
	assert.Equal(t, 1, c.State().Get("k"), "without a store State is the plain map, as before")
}

func TestActivationCodeStateFailed_String(t *testing.T) {
	assert.Equal(t, "State store failed", ActivationCodeStateFailed.String())
	assert.False(t, NewActivationResult("c", ActivationCodeStateFailed).IsError(), "no error recorded")
}

func TestStateStore_NoopTurnsTheStoreOff(t *testing.T) {
	c := counter(t, statestore.NewMemory())
	require.True(t, c.HasStateStore())
	require.NoError(t, c.SetStateStore(statestore.Noop{}))
	assert.False(t, c.HasStateStore())
	assert.Empty(t, c.StateScope())
	assert.Equal(t, ActivationCodeOK, activate(t, c, "ok").Code())
	assert.Equal(t, 1, c.State().Get("count"))
}

func TestStateStore_DefaultIsVolatile(t *testing.T) {
	c := mustNew("v", WithInputs("in"), WithActivationFunc(func(_ context.Context, this *Component) error {
		this.State().Set("f", func() {}) // not encodable: fine without a store
		return nil
	}))
	assert.False(t, c.HasStateStore())
	assert.Empty(t, c.StateScope())
	assert.Equal(t, ActivationCodeOK, activate(t, c, "ok").Code())
}
