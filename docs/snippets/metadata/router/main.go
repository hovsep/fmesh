// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	router, err := component.New("router",
		component.WithInputs("in"),
		component.WithOutputs("high", "low", "normal"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for sig := range this.InputByName("in").Signals().All() {
				out := "normal"
				if p := sig.Meta().ValueOrDefault("priority", "normal"); p == "high" || p == "low" {
					out = p
				}
				if err := this.OutputByName(out).PutSignals(sig); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}

	// Try it without a mesh: put signals, activate once, read the outputs.
	if err := router.InputByName("in").PutSignals(
		signal.New("disk full").WithMeta("priority", "high"),
		signal.New("cpu at 60%"),
		signal.New("nightly backup done").WithMeta("priority", "low"),
	); err != nil {
		log.Fatal(err)
	}
	router.MaybeActivate(context.Background())

	for _, name := range []string{"high", "normal", "low"} {
		fmt.Println(name, router.OutputByName(name).Signals().FirstPayloadOrNil())
	}
	// docs:end body
}
