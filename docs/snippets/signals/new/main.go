// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	sig := signal.New("example payload")
	fmt.Println(sig.Payload())
	// docs:end body
}
