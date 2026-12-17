// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Inspecting-a-run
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

// docs:start decl
func newMesh() *fmesh.FMesh {
	fm, err := fmesh.New("report", fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll))
	if err != nil {
		log.Fatal(err)
	}
	for _, name := range []string{"parse", "validate"} {
		c, err := component.New(name,
			component.WithInputs("in"),
			component.WithOutputs("out"),
			component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
				for p := range this.InputByName("in").Signals().Payloads() {
					if p == "" {
						return errors.New("empty record")
					}
				}
				return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
			}),
		)
		if err != nil {
			log.Fatal(err)
		}
		if err := fm.AddComponents(c); err != nil {
			log.Fatal(err)
		}
	}
	if err := fm.ComponentByName("parse").OutputByName("out").PipeTo(fm.ComponentByName("validate").InputByName("in")); err != nil {
		log.Fatal(err)
	}
	return fm
}

// docs:end decl

func main() {
	// docs:start body
	fm := newMesh()
	_ = fm.ComponentByName("parse").InputByName("in").PutPayloads("a")
	_ = fm.ComponentByName("validate").InputByName("in").PutPayloads("")

	ri, err := fm.Run(context.Background())
	if err != nil {
		log.Printf("mesh stopped: %v (after %v)", err, ri.Duration())
	}
	if last := ri.Cycles.Last(); last != nil {
		fmt.Printf("ran %d cycles\n", last.Number()) // not Cycles.Len(): the history may hold fewer
	}

	for cyc := range ri.Cycles.All() {
		fmt.Printf("cycle #%d: %d activation(s), errors=%v\n",
			cyc.Number(), cyc.ActivationResults().Len(), cyc.HasActivationErrors())
	}

	// docs:start results
	first := ri.Cycles.ByNumber(1)
	for r := range first.ActivationResults().All() { // component-name order
		fmt.Println(r.ComponentName(), r.Code(), r.IsError())
	}
	if r := first.ActivationResults().ByName("validate"); r.IsError() {
		fmt.Println("validate failed:", r.Err())
	}
	fmt.Println(first.AllErrorsCombined())
	// docs:end results
	// docs:end body
}
