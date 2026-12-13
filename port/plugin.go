package port

import "fmt"

// Plugin defines the port plugin interface. Init runs inside NewInput or
// NewOutput after all other options, before the port belongs to a component.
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
