package fmesh

import (
	"errors"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/statestore"
)

// stateStoreConfig is the store WithStateStore gives every component.
type stateStoreConfig struct {
	store statestore.Store
	opts  []component.StateOption
}

// WithStateStore is a mesh option that keeps the State of every component in
// store: each component added without a store of its own gets this one, with
// opts, through component.SetStateStore. A component's own store, set before
// it is added, wins. Each component is stored under its own scope (see
// Component.StateScope), so one store serves the whole mesh.
func WithStateStore(store statestore.Store, opts ...component.StateOption) Option {
	return func(fm *FMesh) error {
		if store == nil {
			return errors.New("state store must not be nil")
		}
		// Check the options now, so AddComponents cannot fail on them.
		probe, err := component.New("probe")
		if err != nil {
			return err
		}
		if err := probe.SetStateStore(store, opts...); err != nil {
			return err
		}
		fm.stateStore = &stateStoreConfig{store: store, opts: opts}
		return nil
	}
}
