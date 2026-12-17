// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	counter, err := component.New("counter",
		component.WithDescription("counts every signal it sees and passes them on"),
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithInitialState(func(state component.State) {
			state.Set("count", 0)
		}),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			count, err := this.State().GetTyped[int]("count")
			if err != nil {
				return err
			}
			count += this.InputByName("in").Signals().Len()
			this.State().Set("count", count)

			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("counting")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(counter); err != nil {
		log.Fatal(err)
	}

	// State survives between runs of the same mesh.
	for _, batch := range [][]any{{"a", "b"}, {"c"}} {
		if err := counter.InputByName("in").PutPayloads(batch...); err != nil {
			log.Fatal(err)
		}
		if _, err := fm.Run(context.Background()); err != nil {
			log.Fatal(err)
		}
		fmt.Println("count:", counter.State().Get("count"))
	}

	counter.ResetState()
	fmt.Println("after reset:", counter.State().Has("count"))
	// docs:end body
}
