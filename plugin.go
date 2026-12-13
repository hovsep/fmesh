package fmesh

import "fmt"

// Plugin is a mesh plugin, for cross-cutting concerns (component.Plugin is the
// per-component counterpart). Init runs on an empty mesh, so a plugin that
// instruments components registers an OnComponentAdded hook.
type Plugin interface {
	Name() string
	Init(*FMesh) error
}

// WithPlugins is a mesh constructor option that adds plugins.
func WithPlugins(plugins ...Plugin) Option {
	return func(fm *FMesh) error {
		for _, p := range plugins {
			if err := fm.plugins.Add(p); err != nil {
				return err
			}
		}
		return nil
	}
}

// HasPlugin reports whether a plugin with that name is registered.
func (fm *FMesh) HasPlugin(name string) bool {
	return fm.plugins.Has(name)
}

// initPlugins runs every registered plugin's Init, in name order.
func (fm *FMesh) initPlugins() error {
	if err := fm.plugins.InitAll(fm); err != nil {
		return fmt.Errorf("fmesh %q %w", fm.name, err)
	}
	return nil
}
