// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	clock, err := component.New("clock",
		component.WithInputs("ctl"),
		component.WithOutputs("time"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("ctl"), this.OutputByName("time"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	body, err := component.New("body",
		component.WithInputs("time"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			tick := this.InputByName("time").Signals().First()
			fmt.Println("tick", tick.Meta().ValueOrDefault("seq", 0.0), "dt", tick.Meta().ValueOrDefault("delta_t_ms", 0.0), "ms")
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}

	// docs:start hook
	seq := 0
	fm, err := fmesh.New("sim", fmesh.WithHooks(func(h *fmesh.Hooks) {
		h.BeforeRun(func(ctx context.Context, mesh *fmesh.FMesh) error {
			seq++
			tick := signal.New("tick").WithMeta("seq", float64(seq)).WithMeta("delta_t_ms", 10.0)
			return mesh.ComponentByName("clock").InputByName("ctl").PutSignals(tick)
		})
	}))
	// docs:end hook
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(clock, body); err != nil {
		log.Fatal(err)
	}
	_ = clock.OutputByName("time").PipeTo(body.InputByName("time"))

	for range 3 { // one Run is one tick
		if _, err := fm.Run(context.Background()); err != nil {
			log.Fatal(err)
		}
	}
	// docs:end body
}
