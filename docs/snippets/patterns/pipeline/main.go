// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

// docs:start decl
// docs:start builder
func buildPipeline(name string, stages ...*component.Component) (*fmesh.FMesh, error) {
	for i, c := range stages {
		c.Meta().Set("stage", strconv.Itoa(i+1))
		if i > 0 {
			if err := stages[i-1].OutputByName("out").PipeTo(c.InputByName("in")); err != nil {
				return nil, err
			}
		}
	}
	fm, err := fmesh.New(name)
	if err != nil {
		return nil, err
	}
	return fm, fm.AddComponents(stages...)
}

// docs:end builder

func stage(name string, f func(string) string) *component.Component {
	c, err := component.New(name,
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardWithMap(ctx, this.InputByName("in"), this.OutputByName("out"),
				func(s *signal.Signal) *signal.Signal {
					return s.MapPayload(func(p any) any { return f(p.(string)) })
				})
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
	last := stage("exclaim", func(s string) string { return s + "!" })
	fm, err := buildPipeline("text",
		stage("trim", strings.TrimSpace),
		stage("upper", strings.ToUpper),
		last,
	)
	if err != nil {
		log.Fatal(err)
	}

	// docs:start entry
	// Find the entry point by role, not by name.
	first := fm.Components().Find(func(c *component.Component) bool {
		return c.Meta().ValueIs("stage", "1")
	})
	_ = first.InputByName("in").PutPayloads("  hello mesh ")
	// docs:end entry

	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	fmt.Println(last.OutputByName("out").Signals().FirstPayloadOrNil())
	// docs:end body
}
