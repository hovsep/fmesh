// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("double",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			this.State().Upsert("runs", func(old any) any { n, _ := old.(int); return n + 1 })
			for s := range this.InputByName("in").Signals().All() {
				n, err := s.As[int]()
				if err != nil {
					return err
				}
				if err := this.OutputByName("out").PutPayloads(n * 2); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("rerun")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(c); err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	for _, n := range []int{1, 2} {
		_ = c.InputByName("in").PutPayloads(n)
		if _, err := fm.Run(ctx); err != nil {
			log.Fatal(err)
		}
		// Outputs are cleared when the next Run starts; state is kept.
		fmt.Println(slices.Collect(c.OutputByName("out").Signals().Payloads()), c.State().Get("runs"))
	}

	// docs:start clean
	// To start a rerun clean after a failure, clear the inputs first.
	for c := range fm.Components().All() {
		if err := c.ClearInputs(ctx); err != nil {
			log.Fatal(err)
		}
	}
	// docs:end clean
	// docs:end body
}
