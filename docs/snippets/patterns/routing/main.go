// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	// docs:start router
	router, err := component.New("router",
		component.WithInputs("in"),
		component.WithOutputs("passed", "dropped"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for sig := range this.InputByName("in").Signals().All() {
				out := "passed"
				if sig.Meta().ValueIs("genre", "pop") {
					out = "dropped"
				}
				if err := this.OutputByName(out).PutSignals(sig); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	// docs:end router
	if err != nil {
		log.Fatal(err)
	}
	_ = router.InputByName("in").PutSignals(
		signal.New("Paranoid").WithMeta("genre", "metal"),
		signal.New("Toxic").WithMeta("genre", "pop"),
		signal.New("So What").WithMeta("genre", "jazz"),
	)
	router.MaybeActivate(context.Background())
	fmt.Println("passed:", slices.Collect(router.OutputByName("passed").Signals().Payloads()))
	fmt.Println("dropped:", slices.Collect(router.OutputByName("dropped").Signals().Payloads()))
	// docs:end body
}
