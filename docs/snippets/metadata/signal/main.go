// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	sig := signal.New("temperature: 25°C").WithMetaMany(map[string]string{
		"source":   "sensor1",
		"type":     "temperature",
		"priority": "normal",
	})

	// Chain, and assign the result.
	sig = sig.WithMeta("processed", true).WithMeta("confidence", 0.97)

	fmt.Println(sig.Meta().ValueIs("priority", "high"))
	fmt.Println(sig.Meta().ValueOrDefault("priority", "normal"))
	fmt.Println(sig.Meta().ValueOrDefault("confidence", 0.0))

	// Replace all: remove every key, then set the new ones.
	sig = sig.WithoutMeta(sig.Meta().Keys()...).WithMetaMany(map[string]string{"source": "replay"})
	fmt.Println(sig.Meta().All())
	// docs:end body
}
