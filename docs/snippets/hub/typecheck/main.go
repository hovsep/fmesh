// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/plugins/typecheck"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	producer, err := component.New("producer",
		component.WithInputs("go"),
		component.WithOutputs("n"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("n").PutPayloads(1, "two")
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	consumer, err := component.New("consumer",
		component.WithInput("n", typecheck.WithType[int]()), // refuses anything but int
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("typed")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(producer, consumer); err != nil {
		log.Fatal(err)
	}
	_ = producer.OutputByName("n").PipeTo(consumer.InputByName("n"))
	_ = producer.InputByName("go").PutPayloads(true)

	_, err = fm.Run(context.Background())
	fmt.Println(err)
	fmt.Println(errors.Is(err, typecheck.ErrUnexpectedType), consumer.InputByName("n").HasSignals())
	// docs:end body
}
