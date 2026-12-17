// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"context"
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
	c, err := component.New("c",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(c); err != nil {
		log.Fatal(err)
	}
	_ = fm.SetupHooks(func(h *fmesh.Hooks) {
		h.AfterRun(func(ctx context.Context, fm *fmesh.FMesh) error {
			_, err := fm.Run(ctx) // a hook runs inside Run
			fmt.Println("from AfterRun:", err)
			return nil
		})
	})
	_ = c.InputByName("in").PutPayloads(1)
	_, err = fm.Run(context.Background())
	fmt.Println("first run:", err)
	// docs:end body
}
