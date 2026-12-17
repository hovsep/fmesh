// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Hooks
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

func main() {
	// docs:start body
	fm, err := fmesh.New("guarded", fmesh.WithUnlimitedCycles())
	if err != nil {
		log.Fatal(err)
	}
	err = fm.SetupHooks(func(h *fmesh.Hooks) {
		h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			if cc.Cycle.Number() > 100 {
				return errors.New("runaway mesh")
			}
			return nil
		})
	})
	if err != nil {
		log.Fatal(err)
	}
	loop, err := component.New("loop",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(loop); err != nil {
		log.Fatal(err)
	}
	_ = loop.LoopbackPipe("out", "in")
	_ = loop.InputByName("in").PutPayloads("again")

	ri, err := fm.Run(context.Background())
	fmt.Println(err)
	fmt.Println(ri.Cycles.Last().Number())
	// docs:end body
}
