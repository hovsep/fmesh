// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Caveats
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
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	grower, err := component.New("grower",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			extra, err := component.New("extra",
				component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
			)
			if err != nil {
				return err
			}
			err = fm.AddComponents(extra) // during Run: refused, nothing changes
			fmt.Println(errors.Is(err, fmesh.ErrStructureLocked))
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(grower); err != nil {
		log.Fatal(err)
	}
	_ = grower.InputByName("in").PutPayloads(1)
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	fmt.Println("components:", fm.Components().Len())
	// docs:end body
}
