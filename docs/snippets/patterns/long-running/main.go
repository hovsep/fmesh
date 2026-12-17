// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/plugins/feed"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	// docs:start server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch := make(chan feed.Message, 64)
	fm, err := fmesh.New("server",
		feed.WithChannel(ch, feed.WithBatch(0), feed.WithReadTimeout(10*time.Millisecond)),
		fmesh.WithUnlimitedTime(),
		fmesh.WithUnlimitedCycles(),
	)
	if err != nil {
		log.Fatal(err)
	}

	// keepalive loops a signal back to itself, so the mesh outlives quiet spells.
	keepalive, err := component.New("keepalive",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return this.OutputByName("out").PutPayloads(true)
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	parser, err := component.New("parser",
		component.WithInputs("raw"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for p := range this.InputByName("raw").Signals().Payloads() {
				if p == "quit" {
					cancel() // stop the mesh from inside
					return nil
				}
				fmt.Println("event:", p)
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(keepalive, parser); err != nil {
		log.Fatal(err)
	}
	_ = keepalive.LoopbackPipe("out", "in")
	_ = keepalive.InputByName("in").PutPayloads(true)

	go func() { // any producer: a socket, a queue, a ticker
		for _, ev := range []string{"login", "click", "quit"} {
			select {
			case ch <- feed.PutPayloads("parser", "raw", ev):
			case <-ctx.Done(): // Run returned: nothing reads the channel any more
				return
			}
		}
	}()

	_, err = fm.Run(ctx)
	if errors.Is(err, fmesh.ErrRunCanceled) {
		err = nil // canceled on purpose: a clean stop
	}
	fmt.Println("stopped, error:", err)
	// docs:end server
	// docs:end body
}
