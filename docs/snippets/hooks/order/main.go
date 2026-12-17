// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Hooks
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
// trace prints every hook F-Mesh fires, in order.
func trace(event string) { fmt.Println(event) }

func tracedPort(component, name string) port.Option {
	return port.WithHooks(func(h *port.Hooks) {
		h.OnSignalsAdded(func(ctx context.Context, sa *port.SignalsAddedContext) error {
			trace("    OnSignalsAdded " + component + "." + name)
			return nil
		})
		h.OnSignalsDelivered(func(ctx context.Context, d *port.SignalsDeliveredContext) error {
			trace("    OnSignalsDelivered " + component + "." + name)
			return nil
		})
		h.OnClear(func(ctx context.Context, cl *port.ClearContext) error {
			trace("    OnClear " + component + "." + name)
			return nil
		})
	})
}

func traced(name string, out bool) *component.Component {
	opts := []component.Option{
		component.WithInput("in", tracedPort(name, "in")),
		component.WithHooks(func(h *component.Hooks) {
			h.BeforeActivation(func(ctx context.Context, c *component.Component) error {
				trace("    BeforeActivation " + c.Name())
				return nil
			})
			h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
				trace("    AfterActivation " + ac.Component.Name())
				return nil
			})
		}),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			trace("    activation function " + this.Name())
			if out {
				return this.OutputByName("out").PutPayloads(1)
			}
			return nil
		}),
	}
	if out {
		opts = append(opts, component.WithOutput("out", tracedPort(name, "out")))
	}
	c, err := component.New(name, opts...)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

// docs:end decl

func main() {
	// docs:start body
	a, b := traced("a", true), traced("b", false)
	fm, err := fmesh.New("mesh", fmesh.WithHooks(func(h *fmesh.Hooks) {
		h.BeforeRun(func(ctx context.Context, fm *fmesh.FMesh) error { trace("BeforeRun"); return nil })
		h.BeforeCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			trace(fmt.Sprintf("  BeforeCycle #%d", cc.Cycle.Number()))
			return nil
		})
		h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			trace(fmt.Sprintf("  AfterCycle #%d", cc.Cycle.Number()))
			return nil
		})
		h.AfterRun(func(ctx context.Context, fm *fmesh.FMesh) error { trace("AfterRun"); return nil })
	}))
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(a, b); err != nil {
		log.Fatal(err)
	}
	if err := a.OutputByName("out").PipeTo(b.InputByName("in")); err != nil {
		log.Fatal(err)
	}
	if err := a.InputByName("in").PutPayloads(0); err != nil {
		log.Fatal(err)
	}
	fmt.Println("-- Run")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
