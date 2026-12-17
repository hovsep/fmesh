// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Export
package main

import (
	"context"
	"log"
	"os"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/export/mermaid"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	fm, err := fmesh.New("app")
	if err != nil {
		log.Fatal(err)
	}
	noop, err := component.New("noop",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(noop); err != nil {
		log.Fatal(err)
	}

	// docs:start flag
	if os.Getenv("MESH_GRAPH") == "1" { // write the diagram and exit without running
		src, err := mermaid.New().Export(fm)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(fm.Name()+".mmd", src, 0o644); err != nil {
			log.Fatal(err)
		}
		return
	}
	_, err = fm.Run(context.Background())
	// docs:end flag
	if err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
