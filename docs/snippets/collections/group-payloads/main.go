// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	g := signal.NewGroup(10, 20)

	for p := range g.Payloads() { // an iterator, like All()
		fmt.Println(p)
	}

	payload, err := g.FirstPayload() // signal.ErrNoSignalsInGroup if empty
	fmt.Println(payload, err, g.FirstPayloadOrNil())

	// Typed: an error or the default on an empty group or a wrong type
	n, err := g.FirstAs[int]()
	fmt.Println(n, err, g.FirstPayloadOrDefault(0))
	// docs:end body
}
