// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("processor", component.WithInputs("data", "control"))
	if err != nil {
		log.Fatal(err)
	}
	control := c.InputByName("control")
	_ = control.PutPayloads("stop")

	if err := c.RemoveInputs("control"); err != nil {
		log.Fatal(err)
	}
	fmt.Println(c.InputByName("control") == nil)                     // gone from the component
	fmt.Println(control.ComponentName() == "", control.HasSignals()) // a free port, signals kept

	fmt.Println(c.RemoveInputs("data", "typo")) // an unknown name: nothing is removed
	fmt.Println(c.Inputs().Len())
	// docs:end body
}
