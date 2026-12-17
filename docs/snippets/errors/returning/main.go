// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Error-handling
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

// docs:start decl
// docs:start func
func double(ctx context.Context, this *component.Component) error {
	// Written before the error: still sent downstream under a tolerant strategy.
	if err := this.OutputByName("log").PutPayloads("activated"); err != nil {
		return err
	}

	// An error on an empty port (signal.ErrNoSignalsInGroup) or a non-int payload
	n, err := this.InputByName("in").Signals().FirstAs[int]()
	if err != nil {
		return fmt.Errorf("reading in: %w", err)
	}
	return this.OutputByName("out").PutPayloads(n * 2)
}

// docs:end func
// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("double",
		component.WithInputs("in"),
		component.WithOutputs("out", "log"),
		component.WithActivationFunc(double),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutPayloads("not a number")
	r := c.MaybeActivate(context.Background())
	fmt.Println(r.Code(), r.IsError())
	fmt.Println(r.Err())
	fmt.Println(c.OutputByName("log").Signals().FirstPayloadOrNil())
	// docs:end body
}
