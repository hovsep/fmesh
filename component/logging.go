package component

import (
	"errors"
	"log/slog"
)

// newDefaultLogger returns the logger a component uses until it gets one from
// WithLogger, SetLogger or its mesh: it discards every record.
func newDefaultLogger(componentName string) *slog.Logger {
	return slog.New(slog.DiscardHandler).With("component", componentName)
}

// Logger returns the component's logger. Every record carries the component
// name as the "component" attribute, and the mesh name as "mesh" when the
// logger comes from the mesh.
func (c *Component) Logger() *slog.Logger {
	return c.logger
}

// WithLogger is a component constructor option that sets a custom logger.
// A custom logger is never overridden by the mesh logger.
func WithLogger(logger *slog.Logger) Option {
	return func(c *Component) error {
		return c.SetLogger(logger)
	}
}

// SetLogger sets a custom logger, with the "component" attribute added, so
// Logger() does not return the same *slog.Logger. Pass a base logger, not a
// Logger() result, or the attribute appears twice. A custom logger is never
// overridden by the mesh logger.
func (c *Component) SetLogger(logger *slog.Logger) error {
	if logger == nil {
		return errors.New("logger cannot be nil")
	}
	c.logger = logger.With("component", c.name)
	c.customLogger = true
	return nil
}

// InheritLogger sets the given logger, with the "component" attribute added,
// only when the component has no custom logger. Called by the mesh when the
// component is added, so components share the mesh logger by default.
func (c *Component) InheritLogger(logger *slog.Logger) {
	if c.customLogger || logger == nil {
		return
	}
	c.logger = logger.With("component", c.name)
}
