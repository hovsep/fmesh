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
	var ErrBadInput = errors.New("bad input")

	c, err := component.New("c",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			panic(ErrBadInput)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutPayloads(1)
	r := c.MaybeActivate(context.Background())
	fmt.Println(r.Code(), r.IsPanic(), errors.Is(r.Err(), ErrBadInput))
	// docs:end body
}
