// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	c, err := component.New("reader",
		component.WithInput("data",
			port.WithMeta("type", "primary"),
			port.WithMeta("required", true),
		),
		component.WithInput("config", port.WithMeta("required", false)),
	)
	if err != nil {
		log.Fatal(err)
	}

	c.InputByName("config").Meta().
		Set("type", "configuration").
		Set("reload", "on-change")

	required := c.Inputs().Filter(func(p *port.Port) bool {
		return p.Meta().ValueIs("required", true)
	})
	for p := range required.All() {
		fmt.Println(p.Name(), p.Meta().ValueOrDefault("type", ""))
	}
	// docs:end body
}
