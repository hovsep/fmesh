// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Plugins
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

// docs:start decl
// docs:start plugin
type PricePlugin struct{}

func (PricePlugin) Name() string { return "price" }

func (PricePlugin) Init(c *component.Component) error {
	// Add ports
	if err := c.AddInputs("price_in"); err != nil {
		return err
	}
	if err := c.AddOutputs("price_out"); err != nil {
		return err
	}

	// Add behavior
	if err := c.SetupHooks(func(h *component.Hooks) {
		h.OnCreation(func(ctx context.Context, this *component.Component) error {
			this.State().Set("base_price", 77.5)
			return nil
		})
		// Emit only after the component's own function succeeded.
		h.AfterActivation(func(ctx context.Context, ac *component.ActivationContext) error {
			if ac.Result.Code() != component.ActivationCodeOK {
				return nil
			}
			base := ac.Component.State().GetOrDefault("base_price", 0.0).(float64)
			return ac.Component.OutputByName("price_out").PutPayloads(base * 2)
		})
	}); err != nil {
		return err
	}

	// Add metadata
	c.Meta().Set("plugin/price/version", "v1.2.4")
	return nil
}

// docs:end plugin
// docs:end decl

func main() {
	// docs:start body
	c, err := component.New("priced",
		component.WithInputs("i1"),
		component.WithOutputs("o1"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
		component.WithPlugins(PricePlugin{}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(c.HasPlugin("price"), c.Inputs().Len(), c.Meta().ValueOrDefault("plugin/price/version", ""))

	_ = c.InputByName("price_in").PutPayloads(true)
	c.MaybeActivate(context.Background())
	fmt.Println(c.OutputByName("price_out").Signals().FirstPayloadOrNil())
	// docs:end body
}
