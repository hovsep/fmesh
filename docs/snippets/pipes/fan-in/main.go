// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Pipes
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
func source(name string) *component.Component {
	c, err := component.New(name,
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("out").PutPayloads("from " + name)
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
	charlie, alpha, bravo := source("charlie"), source("alpha"), source("bravo")

	fm, err := fmesh.New("fan-in")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(charlie, alpha, bravo, sink); err != nil {
		log.Fatal(err)
	}
	// docs:start pipe
	// Several outputs piped to one input, wired in any order:
	for _, c := range []*component.Component{charlie, alpha, bravo} {
		if err := c.OutputByName("out").PipeTo(sink.InputByName("in")); err != nil {
			log.Fatal(err)
		}
	}
	// docs:end pipe
	for _, c := range []*component.Component{charlie, alpha, bravo} {
		_ = c.InputByName("in").PutPayloads("go")
	}
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// Arrival order is upstream component-name order.
	fmt.Println(slices.Collect(sink.OutputByName("out").Signals().Payloads()))
	// docs:end body
}
