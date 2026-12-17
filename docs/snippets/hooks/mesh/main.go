// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Hooks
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
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	err = fm.SetupHooks(func(h *fmesh.Hooks) {
		h.OnComponentAdded(func(ctx context.Context, ca *fmesh.ComponentAddedContext) error {
			fmt.Printf("added %q\n", ca.Component.Name())
			return nil
		})
		h.BeforeRun(func(ctx context.Context, fm *fmesh.FMesh) error {
			fmt.Printf("starting mesh %q\n", fm.Name())
			return nil
		})
		h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			fmt.Printf("cycle #%d starts\n", cc.Cycle.Number())
			return nil
		})
		h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			fmt.Printf("cycle #%d: %d activation(s)\n", cc.Cycle.Number(), cc.Cycle.ActivationResults().Len())
			return nil
		})
		h.AfterRun(func(ctx context.Context, fm *fmesh.FMesh) error {
			fmt.Printf("mesh %q done\n", fm.Name())
			return nil
		})
	})
	if err != nil {
		log.Fatal(err)
	}

	c, err := component.New("worker",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(c); err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutPayloads(1)
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
