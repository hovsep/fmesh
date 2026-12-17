// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("processor",
		component.WithMeta("layer", "business-logic"),
		component.WithMeta("weight", 0.5),
	)
	if err != nil {
		log.Fatal(err)
	}

	// Components, ports, the mesh and cycles mutate in place: Meta() is the live store.
	c.Meta().Set("version", "2.0").Set("owner", "team-a")
	fmt.Println(c.Meta().Keys())

	c.Meta().Clear().SetMany(map[string]string{"layer": "business-logic", "criticality": "high"})
	fmt.Println(c.Meta().All())
	// docs:end body
}
