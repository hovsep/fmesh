// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	g := signal.NewGroup().
		With(signal.New("low").WithMeta("priority", "low")).
		With(signal.New("urgent").WithMeta("priority", "high")).
		With(signal.New("later"))

	fmt.Println(g.First().Payload(), g.Last().Payload())
	fmt.Println(g.Find(signal.MetaEquals("priority", "high")).Payload())
	fmt.Println(g.Find(signal.HasMeta("missing")) == nil) // nil if none
	fmt.Println(g.Len(), g.IsEmpty(), signal.NewGroup().First() == nil)
	// docs:end body
}
