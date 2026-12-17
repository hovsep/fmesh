// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

// docs:start decl
// docs:start func
func sum(ctx context.Context, this *component.Component) error {
	total := 0
	for sig := range this.InputByName("in").Signals().All() {
		n, err := sig.As[int]() // an error, not a panic, for a payload of another type
		if err != nil {
			return err
		}
		total += n
	}
	return this.OutputByName("out").PutSignals(signal.New(total))
}

// docs:end func
// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("sum",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(sum),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := c.InputByName("in").PutPayloads(1, 2, 3); err != nil {
		log.Fatal(err)
	}

	result := c.MaybeActivate(context.Background()) // one activation, no mesh
	fmt.Println(result.Code(), c.OutputByName("out").Signals().FirstPayloadOrNil())
	// docs:end body
}
