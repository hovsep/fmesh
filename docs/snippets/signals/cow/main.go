// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	original := signal.New("hello")
	tagged := original.WithMeta("source", "sensor1")

	fmt.Println(original.Meta().Has("source")) // the original never changes
	fmt.Println(tagged.Meta().Has("source"))

	// Meta() returns a copy: changing it does not change the signal.
	tagged.Meta().Set("source", "forged")
	fmt.Println(tagged.Meta().ValueOrDefault("source", ""))

	// So always assign the result of a change.
	tagged = tagged.WithMeta("processed", true)
	fmt.Println(tagged.Meta().Keys())
	// docs:end body
}
