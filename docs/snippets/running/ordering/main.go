// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func emitter(name string, payloads ...any) *component.Component {
	c, err := component.New(name,
		component.WithInputs("go"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("out").PutPayloads(payloads...)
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
		component.WithInputs("i3", "i1", "i2"),
		component.WithOutputs("seen"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			// All inputs at once: port-name order, then arrival order within a port.
			return this.OutputByName("seen").PutSignalGroups(this.Inputs().Signals())
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	charlie, alpha, bravo := emitter("charlie", "c1"), emitter("alpha", "a1", "a2"), emitter("bravo", "b1")
	fm, err := fmesh.New("order")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(sink, charlie, bravo, alpha); err != nil {
		log.Fatal(err)
	}
	_ = charlie.OutputByName("out").PipeTo(sink.InputByName("i1"))
	_ = bravo.OutputByName("out").PipeTo(sink.InputByName("i1"))
	_ = alpha.OutputByName("out").PipeTo(sink.InputByName("i1"))
	_ = sink.InputByName("i3").PutPayloads("seeded on i3")
	_ = sink.InputByName("i2").PutPayloads("seeded on i2")
	for _, c := range []*component.Component{charlie, alpha, bravo} {
		_ = c.InputByName("go").PutPayloads(true)
	}

	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	for s := range sink.OutputByName("seen").Signals().All() {
		fmt.Println(s.Payload())
	}
	// docs:end body
}
