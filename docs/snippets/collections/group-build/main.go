// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"fmt"
	"slices"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	group := signal.NewGroup(1, "hello", 3.14, true)

	// Copy-on-write: assign the result.
	group = group.With(signal.New(42), nil) // nil signals are skipped
	group = group.WithPayloads(5, 6, 7)
	group = group.Join(signal.NewGroup("x", "y"))

	fmt.Println(slices.Collect(group.Payloads()))
	// docs:end body
}
