// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	// Upstream changed int -> int64:
	sig := signal.New(int64(42))

	price := sig.PayloadOrDefault(0) // 0, and nothing tells you why
	fmt.Println(price)

	_, err := sig.As[int]() // the error says what happened
	fmt.Println(err)
	// docs:end body
}
