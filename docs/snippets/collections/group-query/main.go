// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"fmt"
	"slices"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	g := signal.NewGroup().
		With(signal.New(1).WithMeta("priority", "high").WithMeta("processed", true)).
		With(signal.New(42).WithMeta("retry", true).WithMeta("processed", true)).
		With(signal.New([]int{4, 5}).WithMeta("processed", true))

	high := g.Filter(signal.MetaEquals("priority", "high")) // a new group
	fmt.Println(high.Len())
	fmt.Println(g.Any(signal.HasMeta("urgent")), g.Every(signal.HasMeta("processed")), g.Count(signal.HasMeta("retry")))

	fmt.Println(g.ContainsPayload(42))              // any comparable value
	fmt.Println(g.Any(func(s *signal.Signal) bool { // slices, maps: write the predicate
		xs, err := s.As[[]int]()
		return err == nil && slices.Contains(xs, 5)
	}))
	// docs:end body
}
