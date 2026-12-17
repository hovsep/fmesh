// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	g := signal.NewGroup("a", "b", "c")

	// On every signal in the group (copy-on-write)
	tagged := g.WithMetaOnEach("batch", "2026-12-17").WithMetaOnEach("draft", true)
	tagged = tagged.WithoutMetaOnEach("draft")

	// On the group's own store, separate from its signals
	tagged = tagged.WithMeta("source", "pipeline")

	fmt.Println(tagged.First().Meta().All())
	fmt.Println(tagged.Meta().All())
	fmt.Println(g.First().Meta().IsEmpty()) // the original group never changes
	// docs:end body
}
