// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	outer, err := component.New("outer", component.WithInputs("time", "data"))
	if err != nil {
		log.Fatal(err)
	}
	inner, err := component.New("inner", component.WithInputs("time", "data"))
	if err != nil {
		log.Fatal(err)
	}
	_ = outer.InputByName("time").PutPayloads(1)
	_ = outer.InputByName("data").PutPayloads("x")
	ctx := context.Background()

	err = port.MultiForward(ctx,
		port.Pair{From: outer.InputByName("time"), To: inner.InputByName("time")},
		port.Pair{From: outer.InputByName("data"), To: inner.InputByName("data")},
	)
	fmt.Println(err, inner.Inputs().SignalsCount())

	// A nil port (here a typo in a name) is an error that names the pair, not a panic.
	err = port.MultiForward(ctx,
		port.Pair{From: outer.InputByName("tmie"), To: inner.InputByName("time")},
	)
	fmt.Println(err)
	// docs:end body
}
