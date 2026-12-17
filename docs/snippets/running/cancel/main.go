// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// Cancel after the third cycle, from a hook (any goroutine could call cancel).
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fm, err := fmesh.New("cancelable",
		fmesh.WithUnlimitedCycles(),
		fmesh.WithHooks(func(h *fmesh.Hooks) {
			h.AfterCycle(func(_ context.Context, cc *fmesh.CycleContext) error {
				if cc.Cycle.Number() == 3 {
					cancel()
				}
				return nil
			})
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	ticker, err := component.New("ticker",
		component.WithInputs("tick"),
		component.WithOutputs("tick"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("tick").PutPayloads(true)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(ticker); err != nil {
		log.Fatal(err)
	}
	_ = ticker.LoopbackPipe("tick", "tick")
	_ = ticker.InputByName("tick").PutPayloads(true)

	ri, err := fm.Run(ctx)
	fmt.Println(err)
	fmt.Println(errors.Is(err, fmesh.ErrRunCanceled), errors.Is(err, context.Canceled), ri.Cycles.Len())
	// docs:end body
}
