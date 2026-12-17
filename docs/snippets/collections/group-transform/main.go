// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"fmt"
	"slices"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	g := signal.NewGroup(1, "two", 3)

	isInt := func(s *signal.Signal) bool { _, err := s.As[int](); return err == nil }
	double := func(p any) any { return p.(int) * 2 }

	doubled := g.MapPayloadsIf(isInt, double)         // only ints; others kept as they are
	doubledAll := g.Filter(isInt).MapPayloads(double) // every payload of a filtered group
	fmt.Println(slices.Collect(doubled.Payloads()), slices.Collect(doubledAll.Payloads()))

	// Whole-signal mappers; a nil result is dropped.
	tagged := g.Map(func(s *signal.Signal) *signal.Signal {
		return s.WithMeta("seen", true)
	})
	onlyInts := g.MapIf(isInt, func(s *signal.Signal) *signal.Signal {
		return s.WithMeta("kind", "int")
	})
	fmt.Println(tagged.Every(signal.HasMeta("seen")), onlyInts.Count(signal.HasMeta("kind")))
	// docs:end body
}
