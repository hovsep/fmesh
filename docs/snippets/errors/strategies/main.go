// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Error-handling
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/cycle"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
func newMesh(strategy fmesh.ErrorHandlingStrategy) (*fmesh.FMesh, *component.Component) {
	fm, err := fmesh.New("mesh", fmesh.WithErrorHandlingStrategy(strategy))
	if err != nil {
		log.Fatal(err)
	}
	flaky, err := component.New("flaky",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for p := range this.InputByName("in").Signals().Payloads() {
				if err := this.OutputByName("out").PutPayloads(p); err != nil {
					return err
				}
				if p == "bad" {
					return errors.New("bad input") // "bad" was already put on "out"
				}
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	sink, err := component.New("sink",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(flaky, sink); err != nil {
		log.Fatal(err)
	}
	_ = flaky.OutputByName("out").PipeTo(sink.InputByName("in"))
	return fm, sink
}

// docs:end decl

func main() {
	// docs:start body
	for _, s := range []struct {
		name     string
		strategy fmesh.ErrorHandlingStrategy
	}{
		{"StopOnFirstErrorOrPanic", fmesh.StopOnFirstErrorOrPanic}, // the default
		{"StopOnFirstPanic", fmesh.StopOnFirstPanic},
		{"IgnoreAll", fmesh.IgnoreAll},
	} {
		fm, sink := newMesh(s.strategy)
		_ = fm.ComponentByName("flaky").InputByName("in").PutPayloads("bad", "good")

		ri, err := fm.Run(context.Background())
		fmt.Println(s.name)
		fmt.Println("  Run error:", err)
		fmt.Println("  cycles with errors:", ri.Cycles.Count(func(c *cycle.Cycle) bool { return c.HasActivationErrors() }))
		fmt.Println("  sink got:", sink.OutputByName("out").Signals().Len())
	}
	// docs:end body
}
