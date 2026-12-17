// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	counter, err := component.New("counter",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			this.State().Upsert("seen", func(old any) any {
				n, _ := old.(int)
				return n + this.InputByName("in").Signals().Len()
			})
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}

	// docs:start hook
	// Between cycles, a BeforeCycle hook may put signals: they activate their
	// components in that same cycle.
	fm, err := fmesh.New("fed", fmesh.WithHooks(func(h *fmesh.Hooks) {
		h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			if cc.Cycle.Number() > 3 {
				return nil // stop feeding: the next cycle activates nothing
			}
			in := cc.FMesh.ComponentByName("counter").InputByName("in")
			return in.PutSignalGroupsContext(ctx, signal.NewGroup(cc.Cycle.Number()))
		})
	}))
	// docs:end hook
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(counter); err != nil {
		log.Fatal(err)
	}

	ri, err := fm.Run(context.Background()) // nothing seeded: the hook does it
	fmt.Println(err, ri.Cycles.Len(), counter.State().Get("seen"))
	// docs:end body
}
