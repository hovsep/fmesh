// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	// The payload is a type tag; the numbers live in metadata.
	sig := signal.New("air").
		WithMeta("category", "gas").
		WithMeta("temperature", 26.4).
		WithMeta("humidity", 0.55)

	if sig.Meta().ValueIs("category", "gas") {
		fmt.Println(sig.Meta().ValueOrDefault("temperature", 0.0))
	}
	// docs:end body
}
