// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func noop(context.Context, *component.Component) error { return nil }

// docs:end decl

func main() {
	// docs:start body
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	for _, spec := range []struct{ name, status string }{
		{"api", "active"}, {"cache", "idle"}, {"db", "active"},
	} {
		c, err := component.New(spec.name,
			component.WithInputs("in1", "in2", "in3"),
			component.WithMeta("status", spec.status),
			component.WithActivationFunc(noop))
		if err != nil {
			log.Fatal(err)
		}
		if err := fm.AddComponents(c); err != nil {
			log.Fatal(err)
		}
	}

	// Read
	db := fm.Components().ByName("db")                           // nil if not found
	fmt.Println(db.Inputs().ByName("in1").Name())                // nil if not found
	fmt.Println(db.Inputs().ByNames("in1", "in3", "typo").Len()) // unknown names are skipped
	fmt.Println(fm.Components().First().Name(), fm.Components().Len(), fm.Components().IsEmpty())

	// Query
	isActive := func(c *component.Component) bool {
		return c.Meta().ValueIs("status", "active")
	}
	active := fm.Components().Filter(isActive) // a component.Group, in name order
	fmt.Println(active.Len())
	fmt.Println(fm.Components().Find(isActive).Name()) // first match in name order, or nil
	fmt.Println(fm.Components().Any(isActive), fm.Components().Every(isActive), fm.Components().Count(isActive))
	// docs:end body
}
