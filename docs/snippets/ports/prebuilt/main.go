// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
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
	dataPort, err := port.NewInput("data",
		port.WithDescription("Primary data input"),
		port.WithMeta("type", "primary"),
		port.WithMeta("priority", 1),
	)
	if err != nil {
		log.Fatal(err)
	}
	resultPort, err := port.NewOutput("result", port.WithDescription("Processing results"))
	if err != nil {
		log.Fatal(err)
	}
	resultPort.Meta().Set("type", "data") // metadata can be set later, in place

	c, err := component.New("processor")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(dataPort.ComponentName() == "") // a free port

	if err := c.AttachInputPorts(dataPort); err != nil {
		log.Fatal(err)
	}
	if err := c.AttachOutputPorts(resultPort); err != nil {
		log.Fatal(err)
	}
	fmt.Println(dataPort.ComponentName())

	// An output port is not an input, and a port belongs to one component.
	other, _ := port.NewOutput("other")
	fmt.Println(errors.Is(c.AttachInputPorts(other), port.ErrWrongPortDirection))
	c2, _ := component.New("c2")
	fmt.Println(errors.Is(c2.AttachInputPorts(dataPort), port.ErrAlreadyAttached))
	// docs:end body
}
