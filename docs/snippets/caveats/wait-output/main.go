// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Caveats
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	// docs:start leaky
	c, err := component.New("joiner",
		component.WithInputs("a", "b"),
		component.WithOutputs("log", "out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			if err := this.OutputByName("log").PutPayloads("attempt"); err != nil {
				return err
			}
			if !this.Inputs().AllHaveSignals() {
				return component.ErrWaitKeepingInputs // "attempt" is sent anyway
			}
			return this.OutputByName("out").PutPayloads("done")
		}),
	)
	// docs:end leaky
	if err != nil {
		log.Fatal(err)
	}
	feeder, err := component.New("feeder",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(c, feeder); err != nil {
		log.Fatal(err)
	}
	_ = feeder.OutputByName("out").PipeTo(c.InputByName("b")) // b arrives one cycle later
	_ = c.InputByName("a").PutPayloads(1)
	_ = feeder.InputByName("in").PutPayloads(2)
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// "log" has no pipe, so what was written to it stays there.
	fmt.Println(slices.Collect(c.OutputByName("log").Signals().Payloads()))
	fmt.Println(slices.Collect(c.OutputByName("out").Signals().Payloads()))
	// docs:end body
}
