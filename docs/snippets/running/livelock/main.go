// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	joiner, err := component.New("joiner",
		component.WithInputs("a", "b"),
		component.WithActivationFunc(component.Sequential(
			component.RequireInputs("a", "b"),
			func(ctx context.Context, this *component.Component) error { return nil },
		)),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("stuck")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(joiner); err != nil {
		log.Fatal(err)
	}
	_ = joiner.InputByName("a").PutPayloads(1) // nothing is ever piped to "b"

	_, err = fm.Run(context.Background())
	fmt.Println(errors.Is(err, fmesh.ErrLivelockDetected))
	fmt.Println(err)
	// docs:end body
}
