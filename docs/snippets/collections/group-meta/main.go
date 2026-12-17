// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	g := signal.NewGroup("a")

	g.Meta().Set("k", "v") // changes a copy; g is unchanged
	fmt.Println(g.Meta().Has("k"))

	g = g.WithMeta("k", "v") // correct
	fmt.Println(g.Meta().Has("k"))
	// docs:end body
}
