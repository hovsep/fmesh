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
	double, err := component.New("double",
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
	fm, err := fmesh.New("worker")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(double); err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// docs:start loop
	for _, job := range []int{1, 2, 3} {
		_ = double.InputByName("in").PutPayloads(job)
		if _, err := fm.Run(ctx); err != nil {
			log.Fatal(err)
		}
		fmt.Println(job, "->", double.OutputByName("out").Signals().FirstPayloadOrNil())
	}
	// docs:end loop
	// docs:end body
}
