// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

// docs:start decl
func dropEmpty(signals *signal.Group) (*signal.Group, error) {
	return signals.Filter(func(s *signal.Signal) bool {
		return s.PayloadOrDefault("") != ""
	}), nil
}

func normalize(signals *signal.Group) (*signal.Group, error) {
	return signals.MapPayloads(func(p any) any {
		return strings.ToLower(strings.TrimSpace(p.(string)))
	}), nil
}

// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("cleaner",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(component.Pipeline(
			[]string{"in"}, // input ports, read in this order
			"out",          // one output port
			dropEmpty,      // stages, applied in order
			normalize,
		)),
	)
	if err != nil {
		log.Fatal(err)
	}

	_ = c.InputByName("in").PutPayloads("  Hello ", "", "WORLD")
	c.MaybeActivate(context.Background())
	fmt.Println(slices.Collect(c.OutputByName("out").Signals().Payloads()))
	// docs:end body
}
