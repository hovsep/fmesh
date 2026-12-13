package component

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/hovsep/fmesh/internal/plugin"
	"github.com/hovsep/fmesh/meta"
	"github.com/hovsep/fmesh/port"
)

// Component defines a main building block of FMesh.
type Component struct {
	name         string
	description  string
	meta         *meta.Meta
	inputPorts   *port.Collection
	outputPorts  *port.Collection
	f            ActivationFunc
	attempts     int // activation attempts while f returns an error; 0 or 1 means no retry
	retryIf      func(ctx context.Context, attempt int, err error) bool
	logger       *slog.Logger
	customLogger bool // true when the logger was set explicitly and must not be inherited from the mesh
	state        State
	// owner is the mesh's component collection that holds this component, set
	// and cleared by its Add and Remove. Nil outside a mesh.
	owner   *Collection
	hooks   *Hooks
	plugins *plugin.Registry[*Component]
}

// New creates a new component with the given name and options.
func New(name string, opts ...Option) (*Component, error) {
	c := &Component{
		name:    name,
		meta:    meta.New(),
		logger:  newDefaultLogger(name),
		state:   newState(),
		hooks:   newHooks(),
		plugins: plugin.NewRegistry[*Component](),
	}
	c.inputPorts = port.NewOwningCollection(name, c.structureLocked)
	c.outputPorts = port.NewOwningCollection(name, c.structureLocked)

	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, fmt.Errorf("component %q option failed: %w", name, err)
		}
	}
	// Checked after all options, so WithRetry and WithRetryIf work in any order.
	if c.retryIf != nil && c.attempts < 2 {
		return nil, fmt.Errorf("component %q: WithRetryIf needs WithRetry with at least 2 attempts", name)
	}

	if err := c.initPlugins(); err != nil {
		return nil, err
	}

	// Construction happens outside any run, so there is no run context to inherit.
	if err := c.hooks.onCreation.Trigger(context.Background(), c); err != nil {
		return nil, fmt.Errorf("onCreation hook failed for component %q: %w", name, err)
	}

	return c, nil
}

// Name returns the component's name.
func (c *Component) Name() string {
	return c.name
}

// Description returns the component's description.
func (c *Component) Description() string {
	return c.description
}

// Meta returns the component's metadata store.
func (c *Component) Meta() *meta.Meta {
	return c.meta
}

// WithDescription is a component constructor option that sets the description.
func WithDescription(description string) Option {
	return func(c *Component) error {
		c.description = description
		return nil
	}
}

// WithMeta is a component constructor option that adds or updates one metadata entry.
func WithMeta[T meta.Value](key string, value T) Option {
	return func(c *Component) error {
		c.meta.Set(key, value)
		return nil
	}
}

// structureLocked reports whether the component's mesh is running, which
// freezes its ports and pipes.
func (c *Component) structureLocked() bool {
	return c.owner != nil && c.owner.locked()
}

// detachFromMesh is the owning collection's Detach: the component belongs to no
// mesh and goes back to its own logger unless it has a custom one.
func (c *Component) detachFromMesh() {
	c.owner = nil
	if !c.customLogger {
		c.logger = newDefaultLogger(c.name)
	}
}

// dropPipes removes every pipe into or out of the component's ports.
func (c *Component) dropPipes() error {
	var errs []error
	for out := range c.outputPorts.All() {
		errs = append(errs, out.Unpipe(slices.Collect(out.Pipes().All())...))
	}
	for in := range c.inputPorts.All() {
		for src := range slices.Values(slices.Collect(in.Pipes().All())) {
			errs = append(errs, src.Unpipe(in))
		}
	}
	return errors.Join(errs...)
}

// MeshName returns the name of the mesh the component belongs to, or "" for a
// component that belongs to none.
func (c *Component) MeshName() string {
	if c.owner == nil {
		return ""
	}
	return c.owner.ownerName()
}

// Validate checks that the component can be added to a mesh: it has an activation function.
func (c *Component) Validate() error {
	if c.f == nil {
		return errors.New("activation function is not set")
	}
	return nil
}
