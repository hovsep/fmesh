// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Pipes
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
	countdown, err := component.New("countdown",
		component.WithInputs("n"),
		component.WithOutputs("n"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			n, err := this.InputByName("n").Signals().FirstAs[int]()
			if err != nil {
				return err
			}
			fmt.Println(n)
			if n == 0 {
				return nil // no output: no next activation, the mesh stops
			}
			return this.OutputByName("n").PutPayloads(n - 1)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("loop")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(countdown); err != nil {
		log.Fatal(err)
	}

	// docs:start pipe
	// The same as countdown.OutputByName("n").PipeTo(countdown.InputByName("n")),
	// with an error that names a missing port.
	if err := countdown.LoopbackPipe("n", "n"); err != nil {
		log.Fatal(err)
	}
	// docs:end pipe

	_ = countdown.InputByName("n").PutPayloads(3)
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
