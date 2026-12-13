package port

import "fmt"

// Plugin defines the port plugin interface: the per-port counterpart of
// component.Plugin and fmesh.Plugin.
//
// Init runs inside NewInput or NewOutput, after all other options, so the port
// is complete but belongs to no component yet: ComponentName is empty in Init.
// Read it in a hook instead, which runs once the port is attached.
//
// One plugin value may initialize many ports, for example through
// component.WithIndexedInputs. Keep per-port state out of the plugin, or key it
// by port.
type Plugin interface {
	Name() string
	Init(*Port) error
}

// WithPlugins is a port constructor option that adds plugins.
func WithPlugins(plugins ...Plugin) Option {
	return func(p *Port) error {
		for _, pl := range plugins {
			if err := p.plugins.Add(pl); err != nil {
				return err
			}
		}
		return nil
	}
}

// HasPlugin reports whether a plugin with that name is registered.
func (p *Port) HasPlugin(name string) bool {
	p.mustExist()
	return p.plugins.Has(name)
}

// initPlugins runs every registered plugin's Init, in name order.
func (p *Port) initPlugins() error {
	if err := p.plugins.InitAll(p); err != nil {
		return fmt.Errorf("port %q %w", p.name, err)
	}
	return nil
}
