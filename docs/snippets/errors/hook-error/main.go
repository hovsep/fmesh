// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Error-handling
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
	c, err := component.New("c",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
		component.WithHooks(func(h *component.Hooks) {
			h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
				return errors.New("audit log is full")
			})
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutPayloads(1)
	r := c.MaybeActivate(context.Background())
	fmt.Println(r.Code())

	if hookErr, ok := errors.AsType[*component.HookError](r.Err()); ok {
		fmt.Println("failed in", hookErr.Hook)
	}
	fmt.Println(r.Err())
	// docs:end body
}
