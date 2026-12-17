// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	for _, sig := range []*signal.Signal{
		signal.New(3),
		signal.New(float32(2.5)),
		signal.New(true),
		signal.New("air"),
	} {
		value, ok := sig.AsNumber()
		fmt.Println(value, ok)
	}
	// docs:end body
}
