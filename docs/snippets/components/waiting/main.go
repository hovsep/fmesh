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

// docs:start decl
// inc passes every number on, plus one.
func inc(name string) *component.Component {
	c, err := component.New(name,
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			n, err := this.InputByName("in").Signals().FirstAs[int]()
			if err != nil {
				return err
			}
			return this.OutputByName("out").PutPayloads(n + 1)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

func printCycles(h *fmesh.Hooks) {
	h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
		fmt.Printf("cycle %d:", cc.Cycle.Number())
		for r := range cc.Cycle.ActivationResults().All() {
			fmt.Printf(" %s(%s)", r.ComponentName(), r.Code())
		}
		if cc.Cycle.ActivationResults().IsEmpty() {
			fmt.Print(" nothing activated")
		}
		fmt.Println()
		return nil
	})
}

// docs:end decl

func main() {
	// docs:start body
	// docs:start sum
	sum, err := component.New("sum",
		component.WithInputs("left", "right"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			if !this.Inputs().AllHaveSignals() {
				return component.ErrWaitKeepingInputs // wait, keeping what already arrived
			}
			a := this.InputByName("left").Signals().FirstPayloadOrDefault(0)
			b := this.InputByName("right").Signals().FirstPayloadOrDefault(0)
			return this.OutputByName("out").PutPayloads(a + b)
		}),
	)
	// docs:end sum
	if err != nil {
		log.Fatal(err)
	}
	d1, d2, d3, d4, d5 := inc("d1"), inc("d2"), inc("d3"), inc("d4"), inc("d5")

	fm, err := fmesh.New("join", fmesh.WithHooks(printCycles))
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(d1, d2, d3, d4, d5, sum); err != nil {
		log.Fatal(err)
	}
	if err := port.MultiPipe(
		port.Pipe{From: d1.OutputByName("out"), To: d2.InputByName("in")},
		port.Pipe{From: d2.OutputByName("out"), To: d3.InputByName("in")},
		port.Pipe{From: d3.OutputByName("out"), To: sum.InputByName("left")},
		port.Pipe{From: d4.OutputByName("out"), To: d5.InputByName("in")},
		port.Pipe{From: d5.OutputByName("out"), To: sum.InputByName("right")},
	); err != nil {
		log.Fatal(err)
	}

	// docs:start seed
	// Start both chains in the same cycle.
	_ = d1.InputByName("in").PutPayloads(1)
	_ = d4.InputByName("in").PutPayloads(10)
	// docs:end seed

	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	fmt.Println("sum:", sum.OutputByName("out").Signals().FirstPayloadOrNil())
	// docs:end body
}
