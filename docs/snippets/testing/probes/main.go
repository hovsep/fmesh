// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Testing
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// A thermostat heats while below 20 and cools while above.
	thermostat, err := component.New("thermostat",
		component.WithInputs("temp"),
		component.WithOutputs("temp"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			t, err := this.InputByName("temp").Signals().FirstAs[float64]()
			if err != nil || t == 20 {
				return err
			}
			if t < 20 {
				return this.OutputByName("temp").PutPayloads(t + 1.5)
			}
			return this.OutputByName("temp").PutPayloads(t - 1)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}

	// docs:start probe
	var series []float64
	err = thermostat.SetupHooks(func(h *component.Hooks) {
		h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
			if out := ac.Component.OutputByName("temp"); out.HasSignals() {
				series = append(series, out.Signals().FirstPayloadOrDefault(0.0))
			}
			return nil
		})
	})
	// docs:end probe
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("room", fmesh.WithCyclesLimit(20))
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(thermostat); err != nil {
		log.Fatal(err)
	}
	_ = thermostat.LoopbackPipe("temp", "temp")
	_ = thermostat.InputByName("temp").PutPayloads(15.0)

	_, err = fm.Run(context.Background())

	// docs:start assert
	// Assert properties, not exact values: they survive changes to the model.
	fmt.Println("stopped on its own:", err == nil)
	fmt.Println("stays within 15..22:", slices.Min(series) >= 15 && slices.Max(series) <= 22)
	fmt.Println("overshoots, then settles at 20:", slices.Max(series) > 20 && series[len(series)-1] == 20)
	// docs:end assert
	// docs:end body
}
