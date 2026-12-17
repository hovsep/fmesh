// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("processor",
		component.WithInputs("data", "config"),
		component.WithOutputs("result", "logs"),
	)
	if err != nil {
		log.Fatal(err)
	}

	// Or after construction
	if err := c.AddInputs("control"); err != nil {
		log.Fatal(err)
	}
	if err := c.AddOutputs("debug"); err != nil {
		log.Fatal(err)
	}

	for p := range c.Inputs().All() {
		fmt.Println("in ", p.Name(), p.IsInput())
	}
	for p := range c.Outputs().All() {
		fmt.Println("out", p.Name(), p.IsOutput())
	}
	// docs:end body
}
