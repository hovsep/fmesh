// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func newJoin(name string, wait error) *component.Component {
	c, err := component.New(name,
		component.WithInputs("a", "b"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			if !this.Inputs().AllHaveSignals() {
				return wait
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
	ctx := context.Background()
	for _, c := range []*component.Component{
		newJoin("keeping", component.ErrWaitKeepingInputs),
		newJoin("dropping", component.ErrWaitDroppingInputs),
	} {
		_ = c.InputByName("a").PutPayloads(1)
		r := c.MaybeActivate(ctx)
		fmt.Println(c.Name(), r.IsWaiting(), r.KeepsInputs(), errors.Is(r.Err(), component.ErrWaitingForInputs))
	}
	// docs:end body
}
