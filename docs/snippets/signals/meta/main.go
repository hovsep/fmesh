// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	sig := signal.New("measurement").WithMetaMany(map[string]string{
		"priority": "high",
		"source":   "sensor1",
	})

	// Strings, bools and numbers share one store.
	sig = sig.WithMeta("weight", 0.85)

	// Read: the type comes from the comparison value or the default.
	if sig.Meta().ValueIs("priority", "high") {
		fmt.Println("high priority")
	}
	fmt.Println(sig.Meta().ValueOrDefault("weight", 0.0))

	// Remove: assign the result, as with every change to a signal.
	sig = sig.WithoutMeta("source")
	fmt.Println(sig.Meta().Keys())
	// docs:end body
}
