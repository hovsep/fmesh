// Package plugin provides the registry shared by the mesh-, component- and
// port-level plugin systems: the by-name container, the duplicate check and the init order.
package plugin

import (
	"fmt"
	"maps"
	"slices"
)

// Plugin is the shape every plugin has: a name, and an Init that receives the
// thing being constructed.
type Plugin[T any] interface {
	Name() string
	Init(T) error
}

// Registry is a by-name collection of plugins. The zero value is an empty
// registry ready to use, and costs nothing until the first Add: every port
// holds one, and most ports have no plugins.
type Registry[T any] struct {
	plugins map[string]Plugin[T]
}

// Add registers plugins, failing on the first duplicate name.
func (r *Registry[T]) Add(plugins ...Plugin[T]) error {
	if r.plugins == nil && len(plugins) > 0 {
		r.plugins = make(map[string]Plugin[T], len(plugins))
	}
	for _, p := range plugins {
		name := p.Name()
		if _, exists := r.plugins[name]; exists {
			return fmt.Errorf("plugin %s already registered", name)
		}
		r.plugins[name] = p
	}
	return nil
}

// Has returns true if a plugin with that name is registered.
func (r *Registry[T]) Has(name string) bool {
	return r.plugins[name] != nil
}

// InitAll runs every plugin's Init against the target, in name order: plugins
// register hooks, and hooks fire in registration order.
func (r *Registry[T]) InitAll(target T) error {
	if len(r.plugins) == 0 {
		return nil // sorting the keys of an empty map still allocates
	}
	for _, name := range slices.Sorted(maps.Keys(r.plugins)) {
		if err := r.plugins[name].Init(target); err != nil {
			return fmt.Errorf("plugin %s initialization failed: %w", name, err)
		}
	}
	return nil
}
