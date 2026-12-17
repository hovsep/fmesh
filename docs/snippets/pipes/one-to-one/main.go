// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Pipes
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
// relay forwards everything from "in" to "out".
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
	c1, c2 := relay("c1"), relay("c2")
	fm, err := fmesh.New("one-to-one")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(c1, c2); err != nil {
		log.Fatal(err)
	}

	// docs:start pipe
	// Connect output "out" of c1 to input "in" of c2.
	if err := c1.OutputByName("out").PipeTo(c2.InputByName("in")); err != nil {
		log.Fatal(err)
	}
	// docs:end pipe

	_ = c1.InputByName("in").PutPayloads("hello")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	fmt.Println(c2.OutputByName("out").Signals().FirstPayloadOrNil())
	fmt.Println(c1.OutputByName("out").HasSignals()) // moved through the pipe, then cleared
	// docs:end body
}
