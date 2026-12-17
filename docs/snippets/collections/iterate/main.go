// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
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
func noop(context.Context, *component.Component) error { return nil }

// docs:end decl

func main() {
	// docs:start body
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	for _, name := range []string{"charlie", "alpha", "bravo"} {
		c, err := component.New(name, component.WithInputs("in"), component.WithActivationFunc(noop))
		if err != nil {
			log.Fatal(err)
		}
		if err := fm.AddComponents(c); err != nil {
			log.Fatal(err)
		}
	}

	for c := range fm.Components().All() { // name order
		fmt.Println(c.Name())
	}

	in := fm.ComponentByName("alpha").InputByName("in")
	if err := in.PutPayloads("first", "second"); err != nil {
		log.Fatal(err)
	}
	for s := range in.Signals().All() { // insertion order
		fmt.Println(s.Payload())
	}

	// For a slice, collect it.
	fmt.Println(slices.Collect(in.Signals().Payloads()))
	// docs:end body
}
