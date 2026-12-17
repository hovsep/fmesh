// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	c, err := component.New("sink",
		component.WithInput("data", port.WithHooks(func(h *port.Hooks) {
			h.OnSignalsAdded(func(ctx context.Context, hc *port.SignalsAddedContext) error {
				fmt.Printf("port %q received %d signal(s)\n", hc.Port.Name(), len(hc.SignalsAdded))
				return nil
			})
			h.OnClear(func(ctx context.Context, hc *port.ClearContext) error {
				fmt.Printf("port %q cleared %d signal(s)\n", hc.Port.Name(), hc.SignalsCleared)
				return nil
			})
		})),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("data").PutPayloads(1, 2, 3)
	_ = c.InputByName("data").Clear(context.Background())
	// docs:end body
}
