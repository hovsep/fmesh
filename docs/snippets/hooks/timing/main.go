// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Hooks
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	var (
		start time.Time
		total time.Duration
		timed int
	)
	// One component never activates twice at once, so this needs no lock.
	// Hooks on several components that share one value need a mutex.
	c, err := component.New("slow",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			time.Sleep(time.Millisecond)
			return nil
		}),
		component.WithHooks(func(h *component.Hooks) {
			h.BeforeActivation(func(ctx context.Context, c *component.Component) error {
				start = time.Now()
				return nil
			})
			h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
				total += time.Since(start)
				timed++
				return nil
			})
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	for range 3 {
		_ = c.InputByName("in").PutPayloads(1)
		c.MaybeActivate(ctx)
		_ = c.ClearInputs(ctx)
	}
	fmt.Println(timed, "activations,", total >= 3*time.Millisecond)
	// docs:end body
}
