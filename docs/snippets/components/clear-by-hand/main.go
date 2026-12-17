// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("parser",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return errors.New("bad input")
		}),
		component.WithHooks(func(h *component.Hooks) {
			// Make a failure final: drop the inputs, so a rerun does not replay them.
			h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
				if ac.Result.IsError() {
					return ac.Component.ClearInputs(ctx)
				}
				return nil
			})
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutPayloads("garbage")
	fmt.Println(c.MaybeActivate(context.Background()).Err())
	fmt.Println("inputs left:", c.Inputs().SignalsCount())
	// docs:end body
}
