// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/plugins/autowire"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func listener(name string) *component.Component {
	c, err := component.New(name,
		component.WithInputs("time"),
		component.WithOutputs("log"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for t := range this.InputByName("time").Signals().Payloads() {
				if err := this.OutputByName("log").PutPayloads(fmt.Sprint(name, " got tick ", t)); err != nil {
					return err
				}
			}
			return nil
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
	fm, err := fmesh.New("habitat", autowire.WithBroadcast("time"))
	if err != nil {
		log.Fatal(err)
	}
	clock, err := component.New("clock",
		component.WithInputs("start"),
		component.WithOutputs("time"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("time").PutPayloads(1)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}

	// No PipeTo calls: every output named "time" is wired to every input named "time".
	if err := fm.AddComponents(clock, listener("heart"), listener("lung")); err != nil {
		log.Fatal(err)
	}
	fmt.Println(clock.OutputByName("time").Pipes().Len())

	_ = clock.InputByName("start").PutPayloads(true)
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	for _, name := range []string{"heart", "lung"} {
		fmt.Println(fm.ComponentByName(name).OutputByName("log").Signals().FirstPayloadOrNil())
	}
	// docs:end body
}
