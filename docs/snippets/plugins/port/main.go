// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Plugins
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
// docs:start plugin
type PositiveOnly struct{}

func (PositiveOnly) Name() string { return "positive-only" }

func (PositiveOnly) Init(p *port.Port) error {
	return p.SetupHooks(func(h *port.Hooks) {
		h.OnSignalsAdded(func(ctx context.Context, sc *port.SignalsAddedContext) error {
			for _, s := range sc.SignalsAdded {
				if n, ok := s.Payload().(int); !ok || n <= 0 {
					return fmt.Errorf("port %s wants a positive int", sc.Port.Name())
				}
			}
			return nil
		})
	})
}

// docs:end plugin
// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("counter",
		component.WithInput("count", port.WithPlugins(PositiveOnly{})),
	)
	if err != nil {
		log.Fatal(err)
	}

	// The same plugin on every indexed port, after construction too:
	if err := c.AddIndexedInputs("in", 1, 3, port.WithPlugins(PositiveOnly{})); err != nil {
		log.Fatal(err)
	}

	// Or build the port first:
	extra, err := port.NewInput("extra", port.WithPlugins(PositiveOnly{}))
	if err != nil {
		log.Fatal(err)
	}
	if err := c.AttachInputPorts(extra); err != nil {
		log.Fatal(err)
	}

	fmt.Println(c.InputByName("in2").HasPlugin("positive-only"))
	fmt.Println(c.InputByName("extra").PutPayloads(1, 0))
	fmt.Println(c.InputByName("extra").HasSignals()) // the batch was rolled back
	// docs:end body
}
