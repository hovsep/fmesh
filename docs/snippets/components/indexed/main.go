// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	c, err := component.New("worker",
		component.WithIndexedInputs("in", 0, 3), // in0, in1, in2, in3
		component.WithIndexedOutputs("out", 1, 2),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := c.AddIndexedInputs("extra", 1, 2); err != nil {
		log.Fatal(err)
	}

	for p := range c.Inputs().All() {
		fmt.Print(p.Name(), " ")
	}
	fmt.Println()

	err = c.AddIndexedOutputs("bad", 3, 1)
	fmt.Println(errors.Is(err, port.ErrInvalidRangeForIndexedGroup))
	// docs:end body
}
