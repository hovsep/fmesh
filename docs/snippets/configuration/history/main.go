// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Configuration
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
	fm, err := fmesh.New("long-running",
		fmesh.WithUnlimitedCycles(),
		fmesh.WithCyclesHistoryLimit(10), // keep the 10 most recent cycles
	)
	if err != nil {
		log.Fatal(err)
	}
	countdown, err := component.New("countdown",
		component.WithInputs("n"),
		component.WithOutputs("n"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			n, err := this.InputByName("n").Signals().FirstAs[int]()
			if err != nil || n == 0 {
				return err
			}
			return this.OutputByName("n").PutPayloads(n - 1)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(countdown); err != nil {
		log.Fatal(err)
	}
	_ = countdown.LoopbackPipe("n", "n")
	_ = countdown.InputByName("n").PutPayloads(5000)

	ri, err := fm.Run(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ri.Cycles.Len(), ri.Cycles.First().Number(), ri.Cycles.Last().Number())
	// docs:end body
}
