// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Caveats
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// docs:start select
	slow, err := component.New("slow",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			select {
			case <-time.After(time.Minute): // the slow work
				return nil
			case <-ctx.Done(): // the time limit or a canceled run
				return ctx.Err()
			}
		}),
	)
	// docs:end select
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("mesh", fmesh.WithTimeLimit(50*time.Millisecond))
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(slow); err != nil {
		log.Fatal(err)
	}
	_ = slow.InputByName("in").PutPayloads(1)

	start := time.Now()
	_, err = fm.Run(context.Background())
	fmt.Println("returned within a second:", time.Since(start) < time.Second)
	fmt.Println(errors.Is(err, fmesh.ErrTimeLimitExceeded))
	// docs:end body
}
