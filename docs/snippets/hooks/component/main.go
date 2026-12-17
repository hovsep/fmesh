// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Hooks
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
	c, err := component.New("processor",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			if this.InputByName("in").Signals().FirstPayloadOrDefault("") == "boom" {
				panic("boom")
			}
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
		component.WithHooks(func(h *component.Hooks) {
			h.BeforeActivation(func(ctx context.Context, c *component.Component) error {
				fmt.Println("activation starts")
				return nil
			})
			h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
				r := ac.Result
				switch {
				case r.IsError(), r.IsPanic():
					fmt.Println("failed:", r.Code())
				case r.IsWaiting():
					fmt.Println("waiting for inputs")
				default:
					fmt.Println("done:", r.Code())
				}
				return nil
			})
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	for _, payload := range []string{"fine", "boom"} {
		_ = c.InputByName("in").PutPayloads(payload)
		c.MaybeActivate(ctx)
		_ = c.ClearInputs(ctx)
	}
	// docs:end body
}
