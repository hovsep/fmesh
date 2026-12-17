// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Caveats
package main

import (
	"fmt"
	"log"
	"maps"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	counts := map[string]int{"n": 1}
	received := signal.New(counts) // what two destinations of one fan-out both hold

	// docs:start clone
	m, err := received.As[map[string]int]()
	if err != nil {
		log.Fatal(err)
	}
	next := maps.Clone(m) // your copy: never change what you received
	next["n"]++
	reply := signal.New(next)
	// docs:end clone

	fmt.Println("received:", received.Payload(), "sent:", reply.Payload())
	// docs:end body
}
