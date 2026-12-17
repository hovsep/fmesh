// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func sensor(name string, reading float64) *component.Component {
	c, err := component.New(name,
		component.WithInputs("poll"),
		component.WithOutputs("reading"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("reading").PutPayloads(reading)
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
	// docs:start reduce
	lowest, err := component.New("lowest",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			in := this.InputByName("in").Signals() // one signal per producer per cycle
			readings := make([]float64, 0, in.Len())
			for sig := range in.All() {
				readings = append(readings, sig.Float64OrDefault(0))
			}
			fmt.Println(len(readings), "readings, lowest:", slices.Min(readings)) // or sum, average, majority vote
			return nil
		}),
	)
	// docs:end reduce
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("sensors")
	if err != nil {
		log.Fatal(err)
	}
	sensors := []*component.Component{sensor("s1", 21.5), sensor("s2", 19.0), sensor("s3", 22.1)}
	if err := fm.AddComponents(append(sensors, lowest)...); err != nil {
		log.Fatal(err)
	}
	for _, s := range sensors {
		_ = s.OutputByName("reading").PipeTo(lowest.InputByName("in"))
		_ = s.InputByName("poll").PutPayloads(true)
	}
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
