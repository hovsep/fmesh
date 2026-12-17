// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	reading := signal.New(36.6)

	fmt.Println(reading.PayloadOrDefault(0))   // an untyped 0 is an int: wrong type, default
	fmt.Println(reading.PayloadOrDefault(0.0)) // a float64 default
	fmt.Println(reading.Float64OrDefault(0))   // the one per-type shorthand
	// docs:end body
}
