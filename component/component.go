package component

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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
	parentMesh   ParentMesh
	hooks        *Hooks
	plugins      *plugin.Registry[*Component]
}

// New creates a new component with the given name and options.
func New(name string, opts ...Option) (*Component, error) {
	c := &Component{
		name:        name,
		meta:        meta.New(),
		inputPorts:  port.NewCollection(),
		outputPorts: port.NewCollection(),
		logger:      newDefaultLogger(name),
		state:       newState(),
		hooks:       newHooks(),
		plugins:     plugin.NewRegistry[*Component](),
	}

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

// ParentMesh returns the component's parent mesh.
func (c *Component) ParentMesh() ParentMesh {
	return c.parentMesh
}

// SetParentMesh sets parent mesh.
func (c *Component) SetParentMesh(parentMesh ParentMesh) *Component {
	c.parentMesh = parentMesh
	return c
}

// Validate checks that the component can be added to a mesh: it has an activation function and owns its ports.
func (c *Component) Validate() error {
	if c.f == nil {
		return errors.New("activation function is not set")
	}

	if err := c.validatePortParents("input", c.inputPorts); err != nil {
		return err
	}
	return c.validatePortParents("output", c.outputPorts)
}

func (c *Component) validatePortParents(side string, ports *port.Collection) error {
	for p := range ports.All() {
		switch p.ParentComponent() {
		case nil:
			return fmt.Errorf("%s port %q has no parent component", side, p.Name())
		case c:
		default:
			return fmt.Errorf("%s port %q has wrong parent component", side, p.Name())
		}
	}
	return nil
}
