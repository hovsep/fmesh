package component

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/statestore"
)

// ErrStateStore is wrapped by every failure to load, save, encode or decode
// state through a state store. Such a failure gives ActivationCodeStateFailed.
var ErrStateStore = errors.New("state store failed")

// StateOption configures how a component keeps its State in a store.
type StateOption func(*stateSync)

// WithStateCodec sets the codec. The default is statestore.Gob.
func WithStateCodec(codec statestore.Codec) StateOption {
	return func(s *stateSync) { s.codec = codec }
}

// WithStateScopePrefix puts prefix in front of the scope, for several
// processes or meshes sharing one store.
func WithStateScopePrefix(prefix string) StateOption {
	return func(s *stateSync) { s.prefix = prefix }
}

// WithStateStore is a component option that keeps the component's State in
// store. See SetStateStore.
func WithStateStore(store statestore.Store, opts ...StateOption) Option {
	return func(c *Component) error {
		return c.SetStateStore(store, opts...)
	}
}

// SetStateStore keeps the component's State in store, under the scope
// StateScope returns. The activation function still works on the in-memory
// State; the component syncs it with the store around each activation:
//
//   - Load: before the first activation, before BeforeActivation hooks, every
//     stored key is decoded and set. Stored values win over WithInitialState,
//     which then gives the defaults of a scope never saved.
//   - Commit: after an activation that succeeded or is waiting, once the
//     AfterActivation hooks have run, the keys that changed or were deleted
//     are saved in one batch. In-place changes (a map from Get, mutated)
//     count, because the comparison is on the encoded bytes.
//   - Rollback: after a failed activation, or a failed save, State goes back
//     to the last committed values. With WithRetry, State also goes back
//     before each new attempt, so a failed attempt's changes do not leak into
//     the next one.
//
// A failed load, save, encode or decode gives ActivationCodeStateFailed with
// an error wrapping ErrStateStore; the error handling strategy treats it as
// an error. Every value in State must be encodable by the codec.
//
// Without a store, none of this happens: State is the plain map, nothing is
// encoded and a failed activation keeps its changes. While the component's
// mesh runs it fails with fmesh.ErrStructureLocked.
func (c *Component) SetStateStore(store statestore.Store, opts ...StateOption) error {
	if c.structureLocked() {
		return fmt.Errorf("%w: cannot set the state store of component %q", collection.ErrLocked, c.name)
	}
	if store == nil {
		return fmt.Errorf("component %q: nil state store", c.name)
	}
	if _, ok := store.(statestore.Noop); ok {
		c.state.backend = volatileBackend{}
		return nil
	}
	s := &stateSync{store: store, codec: statestore.Gob()}
	for _, opt := range opts {
		opt(s)
	}
	if s.codec == nil {
		return fmt.Errorf("component %q: nil state codec", c.name)
	}
	c.state.backend = s
	return nil
}

// HasStateStore reports whether the component keeps its State in a store.
func (c *Component) HasStateStore() bool {
	_, ok := c.state.backend.(*stateSync)
	return ok
}

// StateScope returns the key the component's State is stored under:
// prefix + mesh name + "/" + component name. It is empty without a store,
// and the mesh name is empty before the component joins a mesh. Names are not
// escaped, so mesh "a/b" with component "c" and mesh "a" with component "b/c"
// share a scope; so do the components of a nested mesh built anew in every
// activation of several outer components. Give such meshes a scope prefix
// with WithStateScopePrefix.
func (c *Component) StateScope() string {
	return c.state.backend.scope(c)
}

// stateSync is the write-back between State and a store. One per component:
// it holds the bytes last committed for it.
type stateSync struct {
	store       statestore.Store
	codec       statestore.Codec
	prefix      string
	loaded      bool
	loadedScope string            // the scope committed holds
	committed   map[string][]byte // what the store holds for loadedScope
	// resetPending is set by ResetState until the reset reaches the store:
	// a load then replaces the stored keys instead of loading them.
	resetPending bool
}

func (s *stateSync) reset() { s.resetPending = true }

func (s *stateSync) scope(c *Component) string {
	return s.prefix + c.MeshName() + "/" + c.name
}

func (s *stateSync) snapshot(c *Component) (map[string][]byte, error) {
	return s.encodeState(c)
}

func (s *stateSync) restore(c *Component, snapshot map[string][]byte) error {
	return s.restoreState(c, snapshot)
}

// stateBackend keeps State between activations. One per component.
// volatileBackend, the default, keeps nothing: State lives only in its
// volatile map. stateSync writes it back to a statestore.Store.
type stateBackend interface {
	// load runs before the BeforeActivation hooks; an error skips the
	// activation function.
	load(ctx context.Context, c *Component) error
	// settle runs after the AfterActivation hooks.
	settle(ctx context.Context, c *Component, result *ActivationResult)
	// snapshot and restore reset State between retry attempts.
	snapshot(c *Component) (map[string][]byte, error)
	restore(c *Component, snapshot map[string][]byte) error
	// scope is the key State is stored under, empty when volatile.
	scope(c *Component) string
	// reset tells the backend that ResetState wiped State.
	reset()
}

// volatileBackend is the default backend: the no-op store.
type volatileBackend struct{}

func (volatileBackend) load(context.Context, *Component) error                { return nil }
func (volatileBackend) settle(context.Context, *Component, *ActivationResult) {}
func (volatileBackend) snapshot(*Component) (map[string][]byte, error) {
	return nil, nil //nolint:nilnil // nothing to restore
}
func (volatileBackend) restore(*Component, map[string][]byte) error { return nil }
func (volatileBackend) scope(*Component) string                     { return "" }
func (volatileBackend) reset()                                      {}

func stateErr(scope, action string, err error) error {
	return fmt.Errorf("%w: %s %s: %w", ErrStateStore, action, scope, err)
}

// loadState loads the stored state before the first activation, and again
// when the scope changed (the component moved to another mesh). Stored values
// win over the State the component has; keys the store does not have yet
// (defaults from WithInitialState, keys added in a new version, everything
// in a fresh scope) are saved right away, so the store always holds the whole
// State.
func (s *stateSync) loadState(ctx context.Context, c *Component) error {
	scope := s.scope(c)
	if s.loaded && s.loadedScope == scope {
		return nil
	}
	stored, err := s.store.Load(ctx, scope)
	if err != nil {
		return stateErr(scope, "load", err)
	}
	if s.resetPending {
		return s.replaceStored(ctx, c, scope, stored)
	}
	// Decode everything first, so a bad key leaves State untouched.
	decoded := make(map[string]any, len(stored))
	for _, k := range slices.Sorted(maps.Keys(stored)) {
		v, decErr := s.codec.Unmarshal(stored[k])
		if decErr != nil {
			return stateErr(scope, fmt.Sprintf("decode key %q of", k), decErr)
		}
		decoded[k] = v
	}
	missing := make(map[string][]byte)
	for k, v := range c.state.volatile {
		if _, ok := stored[k]; ok {
			continue
		}
		b, encErr := s.codec.Marshal(v)
		if encErr != nil {
			return stateErr(scope, fmt.Sprintf("encode key %q of", k), encErr)
		}
		missing[k] = b
	}
	if len(missing) > 0 {
		if err := s.store.Save(ctx, scope, missing, nil); err != nil {
			return stateErr(scope, "save", err)
		}
	}
	maps.Copy(c.state.volatile, decoded)
	committed := maps.Clone(stored)
	if committed == nil {
		committed = map[string][]byte{} // a store may return a nil map
	}
	maps.Copy(committed, missing)
	s.committed = committed
	s.loadedScope = scope
	s.loaded = true
	return nil
}

// replaceStored makes the store hold exactly State, after ResetState: the
// stored keys State does not have are deleted, and every key State has is
// saved.
func (s *stateSync) replaceStored(ctx context.Context, c *Component, scope string, stored map[string][]byte) error {
	put, err := s.encodeState(c)
	if err != nil {
		return err
	}
	var del []string
	for k := range stored {
		if _, ok := put[k]; !ok {
			del = append(del, k)
		}
	}
	slices.Sort(del)
	if len(put) > 0 || len(del) > 0 {
		if err := s.store.Save(ctx, scope, put, del); err != nil {
			return stateErr(scope, "save", err)
		}
	}
	s.committed = put
	s.loadedScope = scope
	s.loaded = true
	s.resetPending = false
	return nil
}

// commitState saves what changed since the last commit. On a failed save
// State is rolled back, so memory never runs ahead of the store.
func (s *stateSync) commitState(ctx context.Context, c *Component) error {
	current, err := s.encodeState(c)
	if err != nil {
		return errors.Join(err, s.rollbackState(c))
	}
	put := make(map[string][]byte)
	for k, b := range current {
		if !s.unchanged(k, b, c.state.volatile[k]) {
			put[k] = b
		}
	}
	var del []string
	for k := range s.committed {
		if !c.state.Has(k) {
			del = append(del, k)
		}
	}
	if len(put) == 0 && len(del) == 0 {
		s.resetPending = false
		return nil
	}
	slices.Sort(del)
	scope := s.scope(c)
	if err := s.store.Save(ctx, scope, put, del); err != nil {
		return errors.Join(stateErr(scope, "save", err), s.rollbackState(c))
	}
	maps.Copy(s.committed, put)
	for _, k := range del {
		delete(s.committed, k)
	}
	s.resetPending = false
	return nil
}

// unchanged reports whether key k still holds its committed value. Equal
// bytes settle it. Different bytes may still be the same value, because gob
// writes maps in iteration order, so the committed bytes are decoded and
// compared.
func (s *stateSync) unchanged(k string, b []byte, v any) bool {
	old, ok := s.committed[k]
	if !ok {
		return false
	}
	if bytes.Equal(old, b) {
		return true
	}
	prev, err := s.codec.Unmarshal(old)
	return err == nil && reflect.DeepEqual(prev, v)
}

func (s *stateSync) encodeState(c *Component) (map[string][]byte, error) {
	out := make(map[string][]byte, len(c.state.volatile))
	for k, v := range c.state.volatile {
		b, err := s.codec.Marshal(v)
		if err != nil {
			return nil, stateErr(s.scope(c), fmt.Sprintf("encode key %q of", k), err)
		}
		out[k] = b
	}
	return out, nil
}

// rollbackState restores State to the committed values.
func (s *stateSync) rollbackState(c *Component) error {
	s.resetPending = false // a ResetState since the last commit is undone too
	return s.restoreState(c, s.committed)
}

// restoreState sets State to the encoded snapshot: keys not in it are
// removed, keys that still hold their snapshot value keep their Go value (so
// an int stays an int with a codec that does not keep types), and the others
// are decoded again. It works on the map in place, so a State the activation
// function holds stays valid.
func (s *stateSync) restoreState(c *Component, snapshot map[string][]byte) error {
	decoded := make(map[string]any, len(snapshot))
	for _, k := range slices.Sorted(maps.Keys(snapshot)) {
		if v, ok := c.state.volatile[k]; ok && s.holds(snapshot[k], v) {
			continue
		}
		v, err := s.codec.Unmarshal(snapshot[k])
		if err != nil {
			return stateErr(s.scope(c), fmt.Sprintf("roll back key %q of", k), err)
		}
		decoded[k] = v
	}
	for k := range c.state.volatile {
		if _, ok := snapshot[k]; !ok {
			delete(c.state.volatile, k)
		}
	}
	maps.Copy(c.state.volatile, decoded)
	return nil
}

// holds reports whether v is the value encoded in b.
func (s *stateSync) holds(b []byte, v any) bool {
	cur, err := s.codec.Marshal(v)
	if err != nil {
		return false
	}
	if bytes.Equal(cur, b) {
		return true
	}
	prev, err := s.codec.Unmarshal(b)
	return err == nil && reflect.DeepEqual(prev, v)
}

// load loads the stored state, turning a panic in the store or the codec
// into an error.
func (s *stateSync) load(ctx context.Context, c *Component) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = stateErr(s.scope(c), "load", c.panicError(r))
		}
	}()
	return s.loadState(ctx, c)
}

// settle commits State after an activation that succeeded or is waiting,
// and rolls it back after any other. A failure marks the result StateFailed,
// unless it already panicked.
func (s *stateSync) settle(ctx context.Context, c *Component, result *ActivationResult) {
	if !s.loaded {
		return // the load failed: nothing to commit or roll back to
	}
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = stateErr(s.scope(c), "commit", c.panicError(r))
			}
		}()
		if result.Code() == ActivationCodeOK || result.IsWaiting() {
			// The work is done: a run deadline or cancellation must not
			// throw it away.
			err = s.commitState(context.WithoutCancel(ctx), c)
		} else {
			err = s.rollbackState(c)
		}
	}()
	if err == nil {
		return
	}
	if result.Code() != ActivationCodePanicked {
		result.code = ActivationCodeStateFailed
	}
	result.activationErrors = append(result.activationErrors, err)
}
