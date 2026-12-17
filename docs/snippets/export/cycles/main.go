// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Export
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/export/mermaid"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// docs:start decl
func step(name string, fail bool) *component.Component {
	c, err := component.New(name,
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			if fail {
				return errors.New("disk full")
			}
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
	fm, err := fmesh.New("orders", fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll))
	if err != nil {
		log.Fatal(err)
	}
	parse, store := step("parse", false), step("store", true)
	if err := fm.AddComponents(parse, store); err != nil {
		log.Fatal(err)
	}
	_ = parse.OutputByName("out").PipeTo(store.InputByName("in"))
	_ = parse.InputByName("in").PutPayloads("order")

	e := mermaid.New()
	// docs:start after
	ri, err := fm.Run(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	for c := range ri.Cycles.All() {
		frame, err := e.ExportCycle(fm, c) // each component colored by its result
		if err != nil {
			log.Fatal(err)
		}
		name := fmt.Sprintf("cycle-%03d.mmd", c.Number())
		fmt.Println(name, len(frame) > 0) // or os.WriteFile(name, frame, 0o644)
	}
	// docs:end after

	// docs:start during
	// Or export each cycle as it ends, for long runs or a short history:
	err = fm.SetupHooks(func(h *fmesh.Hooks) {
		h.AfterCycle(func(ctx context.Context, cc *fmesh.CycleContext) error {
			frame, err := e.ExportCycle(cc.FMesh, cc.Cycle)
			if err != nil {
				return err
			}
			fmt.Println("live cycle", cc.Cycle.Number(), len(frame) > 0)
			return nil
		})
	})
	// docs:end during
	if err != nil {
		log.Fatal(err)
	}
	_ = parse.InputByName("in").PutPayloads("order")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
