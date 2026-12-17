// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
// factorize builds the inner mesh: one component that splits off prime factors,
// looping back to itself until the number is 1.
func factorize() *fmesh.FMesh {
	inner, err := fmesh.New("factorize")
	if err != nil {
		log.Fatal(err)
	}
	step, err := component.New("step",
		component.WithInputs("n"),
		component.WithOutputs("n", "factor"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			n, err := this.InputByName("n").Signals().FirstAs[int]()
			if err != nil || n < 2 {
				return err // done: stay silent, the inner mesh stops
			}
			f := 2
			for n%f != 0 {
				f++
			}
			if err := this.OutputByName("factor").PutPayloads(f); err != nil {
				return err
			}
			return this.OutputByName("n").PutPayloads(n / f)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := inner.AddComponents(step); err != nil {
		log.Fatal(err)
	}
	if err := step.LoopbackPipe("n", "n"); err != nil {
		log.Fatal(err)
	}
	return inner
}

// docs:end decl

func main() {
	// docs:start body
	inner := factorize() // built once, run on every activation

	factorizer, err := component.New("factorizer",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for sig := range this.InputByName("in").Signals().All() {
				// Outer signal -> inner mesh input
				if err := inner.ComponentByName("step").InputByName("n").PutSignals(sig); err != nil {
					return err
				}
				var factors []any
				// Collect what the inner mesh produces, cycle by cycle.
				if _, err := inner.Run(ctx); err != nil {
					return fmt.Errorf("inner mesh failed: %w", err)
				}
				factors = slices.Collect(inner.ComponentByName("step").OutputByName("factor").Signals().Payloads())
				// Inner mesh output -> outer signal
				if err := this.OutputByName("out").PutPayloads(fmt.Sprint(sig.Payload(), " = ", factors)); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}

	_ = factorizer.InputByName("in").PutPayloads(12, 97)
	factorizer.MaybeActivate(context.Background())
	for s := range factorizer.OutputByName("out").Signals().All() {
		fmt.Println(s.Payload())
	}
	// docs:end body
}
