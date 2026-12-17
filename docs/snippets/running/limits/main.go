// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
// echo sends every signal back to itself: a loop that never ends.
func echo() *component.Component {
	c, err := component.New("echo",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := c.LoopbackPipe("out", "in"); err != nil {
		log.Fatal(err)
	}
	return c
}

// docs:end decl

func main() {
	// docs:start body
	fm, err := fmesh.New("endless", fmesh.WithCyclesLimit(5))
	if err != nil {
		log.Fatal(err)
	}
	c := echo()
	if err := fm.AddComponents(c); err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutPayloads("ping")

	ri, err := fm.Run(context.Background())
	fmt.Println(err)
	fmt.Println(errors.Is(err, fmesh.ErrReachedMaxAllowedCycles), ri.Cycles.Len())

	// An early stop does not drain the last cycle: its outputs stay on the output ports.
	fmt.Println(c.OutputByName("out").Signals().FirstPayloadOrNil())
	// docs:end body
}
