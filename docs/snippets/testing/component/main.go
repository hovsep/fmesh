// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Testing
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("double",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			n, err := this.InputByName("in").Signals().FirstAs[int]()
			if err != nil {
				return err
			}
			return this.OutputByName("out").PutPayloads(n * 2)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	fmt.Println(c.MaybeActivate(ctx).Code()) // no input, no activation

	_ = c.InputByName("in").PutPayloads(21)
	result := c.MaybeActivate(ctx)
	fmt.Println(result.Code() == component.ActivationCodeOK, c.OutputByName("out").Signals().FirstPayloadOrNil())

	_ = c.ClearInputs(ctx) // MaybeActivate leaves inputs alone: the mesh's drain clears them
	_ = c.InputByName("in").PutPayloads("not a number")
	result = c.MaybeActivate(ctx)
	fmt.Println(result.Code(), result.Err())
	// docs:end body
}
