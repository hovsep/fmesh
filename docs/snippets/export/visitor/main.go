// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Export
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
// docs:start visitor
type counter struct{ components, ports, pipes int }

func (c *counter) VisitMesh(*fmesh.FMesh) error                     { return nil }
func (c *counter) VisitComponent(*component.Component) error        { c.components++; return nil }
func (c *counter) VisitPort(*component.Component, *port.Port) error { c.ports++; return nil }
func (c *counter) VisitPipe(from, to *port.Port) error              { c.pipes++; return nil }

// docs:end visitor
// docs:end decl

func main() {
	// docs:start body
	noop := component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil })
	a, err := component.New("a", component.WithOutputs("out"), noop)
	if err != nil {
		log.Fatal(err)
	}
	b, err := component.New("b", component.WithInputs("in"), noop)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(a, b); err != nil {
		log.Fatal(err)
	}
	_ = a.OutputByName("out").PipeTo(b.InputByName("in"))

	// docs:start walk
	var stats counter
	if err := fm.Walk(&stats); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%+v\n", stats)
	// docs:end walk
	// docs:end body
}
