package component

import (
	"fmt"
	"maps"
)

// State is a component's in-memory key-value storage that persists across
// cycles and runs. It has no locking: sharing it between components or
// touching it from port hooks races. Copies share values.
type State struct {
	values map[string]any
}

func newState() State {
	return State{values: make(map[string]any)}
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

// ResetState resets the component state.
func (c *Component) ResetState() {
	c.state = newState()
}

// Has checks if the given key exists in the state.
func (s State) Has(key string) bool {
	_, exists := s.values[key]
	return exists
}

// Get returns the value by key or nil when the key does not exist.
func (s State) Get(key string) any {
	return s.values[key]
}

// GetOrDefault returns the value by key or defaultValue when the key does not exist.
func (s State) GetOrDefault(key string, defaultValue any) any {
	if value, exists := s.values[key]; exists {
		return value
	}

	return defaultValue
}

// Set sets the value for the given key.
func (s State) Set(key string, value any) {
	s.values[key] = value
}

// All returns a copy of every key and value. Mutating it does not affect the
// state.
func (s State) All() map[string]any {
	return maps.Clone(s.values)
}

// Delete deletes the key.
func (s State) Delete(key string) {
	delete(s.values, key)
}

// GetTyped returns the value under key as T, or an error when the key is
// missing or holds another type.
func (s State) GetTyped[T any](key string) (T, error) {
	var zero T
	val, exists := s.values[key]
	if !exists {
		return zero, fmt.Errorf("state key %q not found", key)
	}
	typed, ok := val.(T)
	if !ok {
		return zero, fmt.Errorf("state key %q is %T, not %T", key, val, zero)
	}
	return typed, nil
}

// SetIfAbsent sets the value for key only if it is absent, and reports whether
// it did.
func (s State) SetIfAbsent(key string, value any) bool {
	if _, exists := s.values[key]; exists {
		return false
	}
	s.values[key] = value
	return true
}

// Upsert replaces the value under key with fn applied to it, creating the key
// when absent (fn then receives nil).
func (s State) Upsert(key string, fn func(old any) any) {
	s.values[key] = fn(s.values[key])
}

// Update applies fn to the value under key only if the key exists, and reports
// whether it did.
func (s State) Update(key string, fn func(old any) any) bool {
	old, exists := s.values[key]
	if !exists {
		return false
	}
	s.values[key] = fn(old)
	return true
}

// UpdateAndGet is Upsert that also returns the stored value. Like Upsert and
// unlike Update, it creates the key when absent: fn then receives nil.
func (s State) UpdateAndGet(key string, fn func(old any) any) any {
	updated := fn(s.values[key])
	s.values[key] = updated
	return updated
}

// snapshot returns a shallow copy of the values, for WithRetry.
func (s State) snapshot() map[string]any { return maps.Clone(s.values) }

// restore sets the values back to snapshot in place, so a State the
// activation function holds stays valid. Values are shared with the snapshot:
// a value changed in place is not restored.
func (s State) restore(snapshot map[string]any) {
	clear(s.values)
	maps.Copy(s.values, snapshot)
}
