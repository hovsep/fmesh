package component

import (
	"fmt"
	"maps"
)

// State is a component's key-value storage that persists across cycles and runs.
// With a state store (WithStateStore) it is also kept outside the process.
//
// It has no locking: sharing one State between components, or touching it from
// port hooks (which fire on other activation goroutines), races. Copies of a
// State share its values.
type State struct {
	// volatile is the live working copy, lost with the process unless the
	// backend writes it to a store.
	volatile map[string]any
	backend  stateBackend
}

// newState creates a new component state.
func newState() State {
	return State{volatile: make(map[string]any), backend: volatileBackend{}}
}

// WithInitialState is a component constructor option that initializes the component state.
func WithInitialState(init func(state State)) Option {
	return func(c *Component) error {
		if init != nil {
			init(c.state)
		}
		return nil
	}
}

// State returns the component's state.
func (c *Component) State() State {
	return c.state
}

// ResetState resets the component state. A state store stays set and the
// reset reaches it: the stored keys are deleted at the next commit, or at the
// next load when the component has not loaded its scope yet (so a reset
// before the first activation of a new process is not undone by the load).
// The reset applies to the scope the component saves to next: after a move
// to another mesh that is the new scope, and the old one keeps its keys, as
// it does after any move.
func (c *Component) ResetState() {
	backend := c.state.backend
	c.state = newState()
	c.state.backend = backend
	backend.reset()
}

// Has checks if the given key exists in the state.
func (s State) Has(key string) bool {
	_, exists := s.volatile[key]
	return exists
}

// Get returns the value by key or nil when the key does not exist.
func (s State) Get(key string) any {
	return s.volatile[key]
}

// GetOrDefault returns the value by key or defaultValue when the key does not exist.
func (s State) GetOrDefault(key string, defaultValue any) any {
	if value, exists := s.volatile[key]; exists {
		return value
	}

	return defaultValue
}

// Set sets the value for the given key.
func (s State) Set(key string, value any) {
	s.volatile[key] = value
}

// All returns a copy of every key and value. Mutating it does not affect the
// state.
func (s State) All() map[string]any {
	return maps.Clone(s.volatile)
}

// Delete deletes the key.
func (s State) Delete(key string) {
	delete(s.volatile, key)
}

// GetTyped returns the value under key as T, or an error when the key is
// missing or holds another type.
func (s State) GetTyped[T any](key string) (T, error) {
	var zero T
	val, exists := s.volatile[key]
	if !exists {
		return zero, fmt.Errorf("state key %q not found", key)
	}
	typed, ok := val.(T)
	if !ok {
		return zero, fmt.Errorf("state key %q is %T, not %T", key, val, zero)
	}
	return typed, nil
}

// SetIfAbsent sets the value for the given key only if the key does not already exist.
// Returns true if the value was set, false if the key was already present.
func (s State) SetIfAbsent(key string, value any) bool {
	if _, exists := s.volatile[key]; exists {
		return false
	}
	s.volatile[key] = value
	return true
}

// Upsert replaces the value under key with fn applied to it, creating the key
// when absent (fn then receives nil).
func (s State) Upsert(key string, fn func(old any) any) {
	s.volatile[key] = fn(s.volatile[key])
}

// Update applies the given function to the value associated with the key
// only if the key exists in the state.
// Returns true if the key existed and the function was applied, false otherwise.
func (s State) Update(key string, fn func(old any) any) bool {
	old, exists := s.volatile[key]
	if !exists {
		return false
	}
	s.volatile[key] = fn(old)
	return true
}

// UpdateAndGet is Upsert that also returns the stored value. Like Upsert and
// unlike Update, it creates the key when absent: fn then receives nil.
func (s State) UpdateAndGet(key string, fn func(old any) any) any {
	updated := fn(s.volatile[key])
	s.volatile[key] = updated
	return updated
}
