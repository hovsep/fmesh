// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// docs:start gen
	gen, err := component.New("fibonacci",
		component.WithInputs("i_prev", "i_cur"),
		component.WithOutputs("o_prev", "o_cur"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			prev, err := this.InputByName("i_prev").Signals().FirstAs[int]()
			if err != nil {
				return err
			}
			cur, err := this.InputByName("i_cur").Signals().FirstAs[int]()
			if err != nil {
				return err
			}
			fmt.Print(cur, " ")
			next := prev + cur
			if next > 100 {
				return nil // no output: no next activation, the mesh stops
			}
			if err := this.OutputByName("o_prev").PutPayloads(cur); err != nil {
				return err
			}
			return this.OutputByName("o_cur").PutPayloads(next)
		}),
	)
	// docs:end gen
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("generator")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(gen); err != nil {
		log.Fatal(err)
	}

	// docs:start loop
	_ = gen.LoopbackPipe("o_prev", "i_prev")
	_ = gen.LoopbackPipe("o_cur", "i_cur")

	// Seed the loop before Run.
	_ = gen.InputByName("i_prev").PutPayloads(0)
	_ = gen.InputByName("i_cur").PutPayloads(1)
	// docs:end loop

	ri, err := fm.Run(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("\ncycles:", ri.Cycles.Len())
	// docs:end body
}
