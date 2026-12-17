// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	g := signal.NewGroup(4, 8, 15, 16, 23, 42)

	// Fold payloads into a typed accumulator.
	sum := g.ReducePayloads(0, func(acc int, p any) int {
		n, _ := p.(int)
		return acc + n
	})
	fmt.Println(sum)
	// docs:end body
}
