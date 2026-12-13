package statestore

import "context"

// Noop is the store every component starts with: it keeps nothing, so State
// lives only in memory and nothing is ever encoded. Setting it with
// component.SetStateStore turns a component's store off again.
type Noop struct{}

// Noop is a Store.
var _ Store = Noop{}

// Load implements Store: every scope is empty.
func (Noop) Load(context.Context, string) (map[string][]byte, error) {
	return map[string][]byte{}, nil
}

// Save implements Store: it does nothing.
func (Noop) Save(context.Context, string, map[string][]byte, []string) error { return nil }
