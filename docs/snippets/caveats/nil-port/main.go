// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Caveats
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	typo, err := component.New("typo",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("outt").PutPayloads(1) // the port is "out"
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(typo); err != nil {
		log.Fatal(err)
	}
	_ = typo.InputByName("in").PutPayloads(1)

	_, err = fm.Run(context.Background())
	fmt.Println(errors.Is(err, port.ErrNilPort))
	fmt.Println(err)
	// docs:end body
}
