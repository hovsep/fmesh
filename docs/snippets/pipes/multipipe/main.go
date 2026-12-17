// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Pipes
package main

import (
	"errors"
	"fmt"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	c1, _ := component.New("c1", component.WithOutputs("o1"))
	c2, _ := component.New("c2", component.WithInputs("i1"), component.WithOutputs("o1"))
	c3, _ := component.New("c3", component.WithInputs("i1"))

	err := port.MultiPipe(
		port.Pipe{From: c1.OutputByName("o1"), To: c2.InputByName("i1")},
		port.Pipe{From: c2.OutputByName("o1"), To: c3.InputByName("i1")},
	)
	fmt.Println(err)

	// The failing edge is named; a typo in a port name is an error, not a panic.
	err = port.MultiPipe(
		port.Pipe{From: c1.OutputByName("o1"), To: c3.InputByName("i1")},
		port.Pipe{From: c2.OutputByName("o1"), To: c3.InputByName("input")},
	)
	fmt.Println(err)

	// A pipe goes from an output to an input.
	err = port.MultiPipe(port.Pipe{From: c2.InputByName("i1"), To: c3.InputByName("i1")})
	fmt.Println(err, errors.Is(err, port.ErrInvalidPipeDirection))
	// docs:end body
}
