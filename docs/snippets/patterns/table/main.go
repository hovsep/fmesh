// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

// docs:start decl
// docs:start table
type handler func(this *component.Component, sig *signal.Signal) error

func activationFromTable(handlers map[string]handler) component.ActivationFunc {
	return func(ctx context.Context, this *component.Component) error {
		for sig := range this.InputByName("in").Signals().All() {
			h, ok := handlers[sig.Meta().ValueOrDefault("cmd", "")]
			if !ok {
				continue // ignore unknown commands
			}
			if err := h(this, sig); err != nil {
				return err
			}
		}
		return nil
	}
}

// docs:end table
// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("account",
		component.WithInputs("in"),
		component.WithInitialState(func(s component.State) { s.Set("balance", 0) }),
		component.WithActivationFunc(activationFromTable(map[string]handler{
			"deposit": func(this *component.Component, sig *signal.Signal) error {
				this.State().Upsert("balance", func(old any) any { return old.(int) + sig.PayloadOrDefault(0) })
				return nil
			},
			"withdraw": func(this *component.Component, sig *signal.Signal) error {
				this.State().Upsert("balance", func(old any) any { return old.(int) - sig.PayloadOrDefault(0) })
				return nil
			},
		})),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutSignals(
		signal.New(100).WithMeta("cmd", "deposit"),
		signal.New(30).WithMeta("cmd", "withdraw"),
		signal.New(5).WithMeta("cmd", "audit"), // unknown: ignored
	)
	c.MaybeActivate(context.Background())
	fmt.Println("balance:", c.State().Get("balance"))
	// docs:end body
}
