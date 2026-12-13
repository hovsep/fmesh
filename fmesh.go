package fmesh

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync/atomic"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/internal/plugin"
	"github.com/hovsep/fmesh/meta"
)

// Option is a functional option for configuring an FMesh during construction.
type Option func(*FMesh) error

// FMesh is the functional mesh.
type FMesh struct {
	name        string
	description string
	meta        *meta.Meta
	components  *component.Collection
	runtimeInfo *RuntimeInfo
	logger      *slog.Logger
	config      config
	hooks       *Hooks
	plugins     plugin.Registry[*FMesh]
	livelock    livelockDetector  // per run; reset by cleanUpPreviousRun
	inbox       <-chan Inbound    // per run; nil once closed, so it is not read again
	running     atomic.Bool       // set for the whole of Run; see ErrAlreadyRunning
	stateStore  *stateStoreConfig // nil unless WithStateStore

	// Per-cycle scratch, reused so a cycle does not allocate them: the components
	// ready to activate, and one result slot per component in name order.
	ready []readyComponent
	slots []*component.ActivationResult
}

// New creates a new F-Mesh with the default configuration and applies any provided options.
func New(name string, opts ...Option) (*FMesh, error) {
	fm := &FMesh{
		name:   name,
		meta:   meta.New(),
		logger: newDefaultLogger(name),
		config: newDefaultConfig(),
		hooks:  newHooks(),
	}
	// The structure is frozen for as long as Run is in progress.
	fm.components = component.NewCollection(name, fm.running.Load)
	for _, opt := range opts {
		if err := opt(fm); err != nil {
			return nil, fmt.Errorf("fmesh %q option failed: %w", name, err)
		}
	}
	// Built after the options so the runtime info picks up the configured
	// history limit (Run rebuilds it the same way).
	fm.runtimeInfo = newRuntimeInfo(fm.config.CyclesHistoryLimit)

	// Last, so a plugin sees the fully configured mesh and can rely on anything
	// the options set up.
	if err := fm.initPlugins(); err != nil {
		return nil, err
	}
	return fm, nil
}

// Name returns the name of the F-Mesh.
func (fm *FMesh) Name() string {
	return fm.name
}

// Description returns the description of the F-Mesh.
func (fm *FMesh) Description() string {
	return fm.description
}

// Components returns all components in the mesh.
func (fm *FMesh) Components() *component.Collection {
	return fm.components
}

// ComponentByName returns a component by name.
func (fm *FMesh) ComponentByName(name string) *component.Component {
	return fm.Components().ByName(name)
}

// WithDescription is a constructor option that sets a description on the mesh.
func WithDescription(description string) Option {
	return func(fm *FMesh) error {
		fm.description = description
		return nil
	}
}

// Meta returns the mesh's metadata store.
func (fm *FMesh) Meta() *meta.Meta {
	return fm.meta
}

// WithMeta is a constructor option that adds or updates one metadata entry on the mesh.
func WithMeta[T meta.Value](key string, value T) Option {
	return func(fm *FMesh) error {
		fm.meta.Set(key, value)
		return nil
	}
}

// AddComponents adds components to the mesh. Returns an error if any component is invalid, has a
// duplicate name or already belongs to a mesh (component.ErrAlreadyInMesh), or while the mesh runs
// (ErrStructureLocked); then no component is added or changed. The OnComponentAdded hooks run after all
// components are added, for every component even when one fails, and a failing hook leaves them
// added.
//
// Each call rebuilds the mesh's name-sorted component list, so add a large mesh in one call
// (fm.AddComponents(all...)): n calls of one component cost O(n²), noticeable from about 10⁵.
func (fm *FMesh) AddComponents(components ...*component.Component) error {
	for _, c := range components {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("failed to add component %q: %w", c.Name(), err)
		}
	}

	if err := fm.components.Add(components...); err != nil {
		return fmt.Errorf("failed to add components to mesh: %w", err)
	}

	if fm.stateStore != nil {
		for _, c := range components {
			if !c.HasStateStore() {
				if err := c.SetStateStore(fm.stateStore.store, fm.stateStore.opts...); err != nil {
					return fmt.Errorf("failed to add component %q: %w", c.Name(), err)
				}
			}
		}
	}

	for _, c := range components {
		c.InheritLogger(fm.logger)
	}

	var hookErrs []error
	for _, c := range components {
		// Components are added outside a run, so there is no run context yet.
		if err := fm.hooks.onComponentAdded.TriggerAll(context.Background(), &ComponentAddedContext{FMesh: fm, Component: c}); err != nil {
			hookErrs = append(hookErrs, fmt.Errorf("onComponentAdded hook failed for component %q: %w", c.Name(), err))
		}
	}

	fm.logger.Debug("components added", "added", len(components), "total", fm.Components().Len())
	return errors.Join(hookErrs...)
}

// RemoveComponents removes components by name, the reverse of AddComponents.
// Every pipe into or out of a removed component is unpiped first, pipes
// between two removed components included; the component keeps its ports,
// signals and state, belongs to no mesh and can be added to another. A name
// the mesh has no component for is an error, and then nothing is removed;
// while the mesh runs it fails with ErrStructureLocked.
//
// The OnComponentRemoved hooks run after all components are removed, in the
// order the names were given (a name given twice counts once), like
// OnComponentAdded, for every component even when one fails, and a failing
// hook leaves them removed.
func (fm *FMesh) RemoveComponents(names ...string) error {
	if fm.running.Load() && len(names) > 0 {
		return fmt.Errorf("%w: cannot remove components from mesh %q", ErrStructureLocked, fm.name)
	}
	removed := make([]*component.Component, 0, len(names))
	for _, name := range names {
		c := fm.components.ByName(name)
		if c == nil {
			return fmt.Errorf("failed to remove component %q: mesh %q has no such component", name, fm.name)
		}
		if !slices.Contains(removed, c) {
			removed = append(removed, c)
		}
	}

	var errs []error
	if err := fm.components.Remove(names...); err != nil {
		errs = append(errs, err)
	}
	for _, c := range removed {
		// Components are removed outside a run, so there is no run context.
		if err := fm.hooks.onComponentRemoved.TriggerAll(context.Background(), &ComponentRemovedContext{FMesh: fm, Component: c}); err != nil {
			errs = append(errs, fmt.Errorf("onComponentRemoved hook failed for component %q: %w", c.Name(), err))
		}
	}
	fm.logger.Debug("components removed", "removed", len(removed), "total", fm.Components().Len())
	return errors.Join(errs...)
}

// SetupHooks registers hooks for the mesh using a closure. While the mesh runs
// it fails with ErrStructureLocked and registers nothing: hooks fire on the run
// goroutine and activations, so registering one then would race.
func (fm *FMesh) SetupHooks(configure func(*Hooks)) error {
	if fm.running.Load() {
		return fmt.Errorf("%w: cannot set up hooks of mesh %q", ErrStructureLocked, fm.name)
	}
	configure(fm.hooks)
	return nil
}

// WithHooks is a constructor option that registers hooks for the mesh.
func WithHooks(configure func(*Hooks)) Option {
	return func(fm *FMesh) error {
		configure(fm.hooks)
		return nil
	}
}
