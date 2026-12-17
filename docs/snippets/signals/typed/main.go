// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	sig := signal.New(21.5)

	// As returns an error on a wrong type. It never panics.
	temperature, err := sig.As[float64]()
	fmt.Println(temperature, err)

	_, err = sig.As[int]()
	fmt.Println(err)

	// PayloadOrDefault returns the default on a wrong or missing type.
	retries := signal.New("three").PayloadOrDefault(0)
	fmt.Println(retries)
	// docs:end body
}
