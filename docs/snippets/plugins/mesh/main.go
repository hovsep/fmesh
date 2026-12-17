// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Plugins
package main

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
// docs:start plugin
type ActivationCounter struct {
	count atomic.Int64
}

func (p *ActivationCounter) Name() string { return "activation-counter" }

func (p *ActivationCounter) Init(fm *fmesh.FMesh) error {
	// The mesh is empty here: instrument each component when it arrives.
	return fm.SetupHooks(func(h *fmesh.Hooks) {
		h.OnComponentAdded(func(ctx context.Context, added *fmesh.ComponentAddedContext) error {
			return added.Component.SetupHooks(func(ch *component.Hooks) {
				ch.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
					p.count.Add(1) // component hooks run concurrently
					return nil
				})
			})
		})
	})
}

func (p *ActivationCounter) Count() int64 { return p.count.Load() }

// docs:end plugin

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
	counter := &ActivationCounter{}
	fm, err := fmesh.New("mesh", fmesh.WithPlugins(counter))
	if err != nil {
		log.Fatal(err)
	}
	a, b, c := relay("a"), relay("b"), relay("c")
	if err := fm.AddComponents(a, b, c); err != nil {
		log.Fatal(err)
	}
	_ = a.OutputByName("out").PipeTo(b.InputByName("in"), c.InputByName("in"))
	_ = a.InputByName("in").PutPayloads(1, 2)

	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	fmt.Println(fm.HasPlugin("activation-counter"), counter.Count())
	// docs:end body
}
