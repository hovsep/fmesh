// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Hooks
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	producer, err := component.New("producer",
		component.WithInputs("go"),
		component.WithOutput("result", port.WithHooks(func(h *port.Hooks) {
			h.OnOutboundPipe(func(ctx context.Context, op *port.OutboundPipeContext) error {
				fmt.Printf("pipe %s -> %s.%s\n", op.SourcePort.Name(), op.DestinationPort.ComponentName(), op.DestinationPort.Name())
				return nil
			})
			h.OnSignalsDelivered(func(ctx context.Context, d *port.SignalsDeliveredContext) error {
				fmt.Printf("%s -> %s carried %d signal(s)\n",
					d.SourcePort.Name(), d.DestinationPort.Name(), len(d.SignalsDelivered))
				return nil
			})
		})),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("result").PutPayloads("a", "b")
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	consumer, err := component.New("consumer",
		component.WithInput("data", port.WithHooks(func(h *port.Hooks) {
			h.OnSignalsAdded(func(ctx context.Context, sa *port.SignalsAddedContext) error {
				for _, sig := range sa.SignalsAdded {
					fmt.Printf("%s.%s got %v\n", sa.Port.ComponentName(), sa.Port.Name(), sig.Payload())
				}
				return nil
			})
			h.OnClear(func(ctx context.Context, cl *port.ClearContext) error {
				fmt.Printf("%s cleared %d signal(s)\n", cl.Port.Name(), cl.SignalsCleared)
				return nil
			})
		})),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("traced")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(producer, consumer); err != nil {
		log.Fatal(err)
	}
	if err := producer.OutputByName("result").PipeTo(consumer.InputByName("data")); err != nil {
		log.Fatal(err)
	}
	_ = producer.InputByName("go").PutPayloads(true)
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
