// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	collector, err := component.New("collector", component.WithInputs("in"), component.WithOutputs("out"))
	if err != nil {
		log.Fatal(err)
	}
	src, err := port.NewInput("temperature")
	if err != nil {
		log.Fatal(err)
	}
	_ = src.PutPayloads(21.5, 22.0)
	ctx := context.Background()
	name := "kitchen"

	// docs:start tag
	err = port.ForwardWithMap(ctx, src, collector.InputByName("in"), func(s *signal.Signal) *signal.Signal {
		return s.WithMeta("from", name)
	})
	// docs:end tag
	if err != nil {
		log.Fatal(err)
	}
	for sig := range collector.InputByName("in").Signals().All() {
		fmt.Println(sig.Payload(), "from", sig.Meta().ValueOrDefault("from", ""))
	}

	// docs:start group
	batch := signal.NewGroup("a", "b").WithMetaOnEach("to", "usb")
	// docs:end group
	fmt.Println(batch.Len(), batch.First().Meta().ValueOrDefault("to", ""))
	// docs:end body
}
