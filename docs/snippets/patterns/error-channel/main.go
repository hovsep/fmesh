// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strconv"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// docs:start parser
	parser, err := component.New("parser",
		component.WithInputs("in"),
		component.WithOutputs("out", "errors"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for p := range this.InputByName("in").Signals().Payloads() {
				n, err := strconv.Atoi(p.(string))
				if err != nil { // a bad item, not a fatal error: report it and go on
					if err := this.OutputByName("errors").PutPayloads(err.Error()); err != nil {
						return err
					}
					continue
				}
				if err := this.OutputByName("out").PutPayloads(n); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	// docs:end parser
	if err != nil {
		log.Fatal(err)
	}
	problems, err := component.New("problems",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for p := range this.InputByName("in").Signals().Payloads() {
				fmt.Println("problem:", p)
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("ingest")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(parser, problems); err != nil {
		log.Fatal(err)
	}
	_ = parser.OutputByName("errors").PipeTo(problems.InputByName("in"))
	_ = parser.InputByName("in").PutPayloads("1", "two", "3")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	fmt.Println("parsed:", slices.Collect(parser.OutputByName("out").Signals().Payloads()))
	// docs:end body
}
