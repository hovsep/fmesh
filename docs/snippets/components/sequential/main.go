// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func add(ctx context.Context, this *component.Component) error {
	a, err := this.InputByName("left").Signals().FirstAs[int]()
	if err != nil {
		return err
	}
	b, err := this.InputByName("right").Signals().FirstAs[int]()
	if err != nil {
		return err
	}
	return this.OutputByName("sum").PutPayloads(a + b)
}

func logInputs(ctx context.Context, this *component.Component) error {
	fmt.Println("both inputs are there:", this.Inputs().SignalsCount(), "signals")
	return nil
}

// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("adder",
		component.WithInputs("left", "right"),
		component.WithOutputs("sum"),
		component.WithActivationFunc(component.Sequential(
			component.RequireInputs("left", "right"), // waits, keeping what arrived
			logInputs,
			add,
		)),
	)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	_ = c.InputByName("left").PutPayloads(2)
	fmt.Println(c.MaybeActivate(ctx).Code()) // "right" is empty: wait

	_ = c.InputByName("right").PutPayloads(40)
	fmt.Println(c.MaybeActivate(ctx).Code())
	fmt.Println(c.OutputByName("sum").Signals().FirstPayloadOrNil())
	// docs:end body
}
