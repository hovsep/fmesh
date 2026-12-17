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
	src, a, b, c := relay("src"), relay("a"), relay("b"), relay("c")
	fm, err := fmesh.New("fan-out")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(src, a, b, c); err != nil {
		log.Fatal(err)
	}

	// docs:start pipe
	if err := src.OutputByName("out").PipeTo(
		a.InputByName("in"),
		b.InputByName("in"),
		c.InputByName("in"),
	); err != nil {
		log.Fatal(err)
	}
	// docs:end pipe

	// The wiring, from both ends:
	fmt.Println(src.OutputByName("out").Pipes().Len(), a.InputByName("in").Pipes().First().ComponentName())

	_ = src.InputByName("in").PutPayloads("news")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	for _, dest := range []*component.Component{a, b, c} {
		fmt.Println(dest.Name(), dest.OutputByName("out").Signals().FirstPayloadOrNil())
	}
	// docs:end body
}
