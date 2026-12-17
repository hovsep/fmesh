// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func work(ctx context.Context, this *component.Component) error {
	return this.OutputByName("out").PutPayloads("worked")
}

func newComponent(name string, f component.ActivationFunc) *component.Component {
	c, err := component.New(name,
		component.WithInputs("trigger", "data"),
		component.WithOutputs("out"),
		component.WithActivationFunc(f),
	)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

// docs:end decl

func main() {
	// docs:start body
	// Idle: nothing on "trigger" means nothing to do.
	idle := newComponent("idle", component.When(component.HasSignalsOn("trigger"), work))

	// Needs both: keep what arrived and wait for the rest.
	needy := newComponent("needy", component.Sequential(
		component.RequireInputs("trigger", "data"),
		work,
	))

	ctx := context.Background()
	for _, c := range []*component.Component{idle, needy} {
		_ = c.InputByName("data").PutPayloads(1) // only "data" arrives
		r := c.MaybeActivate(ctx)
		fmt.Println(c.Name(), r.Code(), "keeps inputs:", r.KeepsInputs())
	}

	// An unknown port name fails the activation instead of waiting forever.
	typo := newComponent("typo", component.RequireInputs("trigger", "dta"))
	_ = typo.InputByName("trigger").PutPayloads(1)
	fmt.Println(typo.MaybeActivate(ctx).Err())
	// docs:end body
}
