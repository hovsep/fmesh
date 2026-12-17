// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/plugins/cron"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// docs:start schedules
	fm, err := fmesh.New("sim", cron.WithSchedules(
		cron.Every(2, func(ctx context.Context, c *fmesh.CycleContext) error {
			fmt.Println("every 2nd cycle:", c.Cycle.Number())
			return nil
		}),
		cron.At([]int{1, 5}, func(ctx context.Context, c *fmesh.CycleContext) error {
			fmt.Println("snapshot at cycle", c.Cycle.Number())
			return nil
		}),
		cron.Every(3, func(ctx context.Context, c *fmesh.CycleContext) error {
			fmt.Println("sample:", c.Cycle.Number())
			return nil
		}, cron.WithOffset(1), cron.WithTimes(2)), // cycles 1 and 4
	))
	// docs:end schedules
	if err != nil {
		log.Fatal(err)
	}

	// Something must keep the mesh busy: a schedule does not.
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
	_ = countdown.InputByName("n").PutPayloads(5) // activates in cycles 1 to 6

	ri, err := fm.Run(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("cycles:", ri.Cycles.Len())
	// docs:end body
}
