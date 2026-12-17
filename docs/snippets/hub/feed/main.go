// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/plugins/feed"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	// docs:start feed
	ch := make(chan feed.Message, 8)
	fm, err := fmesh.New("server", feed.WithChannel(ch))
	// docs:end feed
	if err != nil {
		log.Fatal(err)
	}
	parser, err := component.New("parser",
		component.WithInputs("raw"),
		component.WithOutputs("parsed"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for p := range this.InputByName("raw").Signals().Payloads() {
				if err := this.OutputByName("parsed").PutPayloads(strings.ToUpper(p.(string))); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(parser); err != nil {
		log.Fatal(err)
	}

	// docs:start send
	ch <- feed.PutPayloads("parser", "raw", "get /")
	ch <- feed.PutPayloads("parser", "raw", "get /health")
	ch <- feed.Message{ // several deliveries land at the same cycle boundary
		{Component: "parser", Port: "raw", Signals: signal.NewGroup("post /a")},
		{Component: "parser", Port: "raw", Signals: signal.NewGroup("post /b")},
	}
	// docs:end send

	ri, err := fm.Run(context.Background()) // one message per cycle by default
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("cycles:", ri.Cycles.Len())
	fmt.Println(slices.Collect(parser.OutputByName("parsed").Signals().Payloads()))
	// docs:end body
}
