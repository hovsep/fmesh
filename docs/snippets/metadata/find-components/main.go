// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	for _, spec := range []struct{ name, criticality string }{
		{"billing", "high"}, {"emails", "low"}, {"ledger", "high"},
	} {
		c, err := component.New(spec.name,
			component.WithMeta("criticality", spec.criticality),
			component.WithActivationFunc(func(context.Context, *component.Component) error { return nil }),
		)
		if err != nil {
			log.Fatal(err)
		}
		if err := fm.AddComponents(c); err != nil {
			log.Fatal(err)
		}
	}

	critical := fm.Components().Filter(func(c *component.Component) bool {
		return c.Meta().ValueIs("criticality", "high")
	})
	for c := range critical.All() {
		fmt.Println(c.Name())
	}
	// docs:end body
}
