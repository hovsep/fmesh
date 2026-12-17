// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Error-handling
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	attempts := 0
	c, err := component.New("api",
		component.WithInputs("request"),
		component.WithOutputs("response"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			attempts++
			if err := this.OutputByName("response").PutPayloads(fmt.Sprint("attempt ", attempts)); err != nil {
				return err
			}
			if attempts < 3 {
				return errors.New("connection reset")
			}
			return nil
		}),
		component.WithRetry(3), // up to 3 attempts in total
	)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	_ = c.InputByName("request").PutPayloads("GET /")
	r := c.MaybeActivate(ctx)
	// Success on any attempt is a success, and a failed attempt's outputs are removed.
	fmt.Println(r.Code(), slices.Collect(c.OutputByName("response").Signals().Payloads()))

	// All attempts fail: one error per attempt.
	down, err := component.New("down",
		component.WithInputs("request"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return errors.New("connection refused")
		}),
		component.WithRetry(3),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = down.InputByName("request").PutPayloads("GET /")
	r = down.MaybeActivate(ctx)
	fmt.Println(r.Code(), len(r.Errors()))
	fmt.Println(r.Err())
	// docs:end body
}
