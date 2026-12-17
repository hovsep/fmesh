// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Configuration
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// Every ready component sleeps 100ms, as if it waited on the network.
	fm, err := fmesh.New("io-bound", fmesh.WithUnlimitedConcurrency()) // or WithMaxConcurrency(64)
	if err != nil {
		log.Fatal(err)
	}
	for i := range 50 {
		c, err := component.New(fmt.Sprintf("call%02d", i),
			component.WithInputs("in"),
			component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
				select {
				case <-time.After(100 * time.Millisecond):
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}),
		)
		if err != nil {
			log.Fatal(err)
		}
		if err := fm.AddComponents(c); err != nil {
			log.Fatal(err)
		}
		_ = c.InputByName("in").PutPayloads(i)
	}

	ri, err := fm.Run(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	// All 50 wait at the same time: about 100ms, not 50 × 100ms / GOMAXPROCS.
	fmt.Println(ri.Duration() < time.Second)
	// docs:end body
}
