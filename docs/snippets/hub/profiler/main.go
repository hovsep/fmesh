// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/plugins/profiler"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
func relay(name string) *component.Component {
	c, err := component.New(name,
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
	prof := profiler.New() // timing only; profiler.New(profiler.ModeAll) measures everything

	fm, err := fmesh.New("mesh", fmesh.WithPlugins(prof))
	if err != nil {
		log.Fatal(err)
	}
	parse, store := relay("parse"), relay("store")
	if err := fm.AddComponents(parse, store); err != nil {
		log.Fatal(err)
	}
	_ = parse.OutputByName("out").PipeTo(store.InputByName("in"))

	for range 3 {
		_ = parse.InputByName("in").PutPayloads("record")
		if _, err := fm.Run(context.Background()); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Println("runs:", prof.Runs().Count, "cycles:", prof.Cycles().Count)
	for _, c := range prof.TopN(2) {
		fmt.Println(c.Component, "activations:", c.Count)
	}
	// prof.Report() is a printable summary of everything measured, timings included.
	// docs:end body
}
