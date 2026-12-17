// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Export
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/export/mermaid"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
func relay(name string) *component.Component {
	c, err := component.New(name,
		component.WithDescription("forwards what it gets"),
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

// docs:end decl

func main() {
	// docs:start body
	fm, err := fmesh.New("orders")
	if err != nil {
		log.Fatal(err)
	}
	parse, check, store := relay("parse"), relay("check"), relay("store")
	if err := fm.AddComponents(parse, check, store); err != nil {
		log.Fatal(err)
	}
	_ = parse.OutputByName("out").PipeTo(check.InputByName("in"))
	_ = check.OutputByName("out").PipeTo(store.InputByName("in"))

	// docs:start export
	src, err := mermaid.New().Export(fm) // the mesh does not need to run first
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(src)) // or os.WriteFile("mesh.mmd", src, 0o644)
	// docs:end export
	// docs:end body
}
