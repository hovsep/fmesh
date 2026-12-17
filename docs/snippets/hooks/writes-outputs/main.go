// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Hooks
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("processor",
		component.WithInputs("in"),
		component.WithOutputs("out", "audit"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			n, err := this.InputByName("in").Signals().FirstAs[int]()
			if err != nil {
				return err
			}
			return this.OutputByName("out").PutPayloads(n * 2)
		}),
		component.WithHooks(func(h *component.Hooks) {
			// docs:start hook
			h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
				if ac.Result.Code() != component.ActivationCodeOK {
					return nil // write only after a success
				}
				return ac.Component.OutputByName("audit").PutPayloads("processed")
			})
			// docs:end hook
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	for _, payload := range []any{21, "x"} {
		_ = c.ClearOutputs(ctx)
		_ = c.InputByName("in").PutPayloads(payload)
		r := c.MaybeActivate(ctx)
		_ = c.ClearInputs(ctx)
		fmt.Println(r.Code(), c.OutputByName("audit").Signals().Len())
	}
	// docs:end body
}
