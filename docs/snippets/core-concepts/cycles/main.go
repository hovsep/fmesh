// A three-stage chain that prints, after every cycle, which components
// activated in it.
//
// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Core-concepts
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// stage builds a component that appends its name to every string it receives.
func stage(name string) *component.Component {
	c, err := component.New(name,
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for s := range this.InputByName("in").Signals().All() {
				text, err := s.As[string]()
				if err != nil {
					return err
				}
				if err := this.OutputByName("out").PutPayloads(text + " → " + name); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

func main() {
	// docs:start mesh
	parse, enrich, store := stage("parse"), stage("enrich"), stage("store")

	fm, err := fmesh.New("chain", fmesh.WithHooks(func(h *fmesh.Hooks) {
		// AfterCycle runs once per cycle, after its activations and before the drain.
		h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			var names []string
			for r := range cc.Cycle.ActivationResults().All() {
				names = append(names, r.ComponentName())
			}
			if len(names) == 0 {
				names = []string{"nothing activated, so the mesh stops"}
			}
			fmt.Printf("cycle %d: %s\n", cc.Cycle.Number(), strings.Join(names, ", "))
			return nil
		})
	}))
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(parse, enrich, store); err != nil {
		log.Fatal(err)
	}
	if err := port.MultiPipe(
		port.Pipe{From: parse.OutputByName("out"), To: enrich.InputByName("in")},
		port.Pipe{From: enrich.OutputByName("out"), To: store.InputByName("in")},
	); err != nil {
		log.Fatal(err)
	}

	if err := parse.InputByName("in").PutPayloads("order#1", "order#2"); err != nil {
		log.Fatal(err)
	}
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}

	for s := range store.OutputByName("out").Signals().All() {
		fmt.Println(s.Payload())
	}
	// docs:end mesh
}
