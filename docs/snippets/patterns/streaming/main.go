// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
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
// docs:start sink
// Sink is anything that takes lines: stdout, a socket, a no-op in tests.
type Sink interface{ Publish(line string) error }

type stdout struct{}

func (stdout) Publish(line string) error { fmt.Println("published:", line); return nil }

// docs:end sink
// docs:end decl

func main() {
	// docs:start body
	publisher, err := component.New("publisher",
		component.WithInputs("in"),
		component.WithOutputs("stream"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("stream"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	var sink Sink = stdout{}

	// docs:start hook
	fm, err := fmesh.New("dashboard", fmesh.WithHooks(func(h *fmesh.Hooks) {
		h.AfterRun(func(ctx context.Context, mesh *fmesh.FMesh) error {
			for line := range mesh.ComponentByName("publisher").OutputByName("stream").Signals().All() {
				if err := sink.Publish(line.PayloadOrDefault("")); err != nil {
					return err
				}
			}
			return nil
		})
	}))
	// docs:end hook
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(publisher); err != nil {
		log.Fatal(err)
	}
	_ = publisher.InputByName("in").PutPayloads("cpu 12%", "mem 40%")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
