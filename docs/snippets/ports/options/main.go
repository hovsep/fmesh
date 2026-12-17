// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
// PositiveOnly is a port plugin: it refuses anything but positive ints.
type PositiveOnly struct{}

func (PositiveOnly) Name() string { return "positive-only" }

func (PositiveOnly) Init(p *port.Port) error {
	return p.SetupHooks(func(h *port.Hooks) {
		h.OnSignalsAdded(func(ctx context.Context, sc *port.SignalsAddedContext) error {
			for _, s := range sc.SignalsAdded {
				if n, ok := s.Payload().(int); !ok || n <= 0 {
					return fmt.Errorf("port %s wants a positive int, got %v", sc.Port.Name(), s.Payload())
				}
			}
			return nil
		})
	})
}

// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("counter",
		component.WithInput("count",
			port.WithDescription("Items to count"),
			port.WithPlugins(PositiveOnly{}),
		),
		component.WithOutputs("total"),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := c.AddOutput("debug", port.WithMeta("level", "trace")); err != nil {
		log.Fatal(err)
	}

	in := c.InputByName("count")
	fmt.Println(in.Description(), in.HasPlugin("positive-only"))
	fmt.Println(c.OutputByName("debug").Meta().ValueOrDefault("level", ""))

	fmt.Println(in.PutPayloads(3, 4))
	fmt.Println(in.PutPayloads(5, -1)) // the whole batch is refused
	fmt.Println(in.Signals().Len())
	// docs:end body
}
