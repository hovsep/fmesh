// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func noop(context.Context, *component.Component) error { return nil }

// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("joiner",
		component.WithInputs("a", "b", "c"),
		component.WithActivationFunc(noop))
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("b").PutPayloads(2, 3)
	_ = c.InputByName("a").PutPayloads(1)

	fmt.Println(c.Inputs().AllHaveSignals(), c.Inputs().AnyHasSignals())
	fmt.Println(c.Inputs().SignalsCount())                       // signals across all ports
	fmt.Println(slices.Collect(c.Inputs().Signals().Payloads())) // in port-name order
	fmt.Println(c.Inputs().ByNames("a", "b").AllHaveSignals())
	// docs:end body
}
