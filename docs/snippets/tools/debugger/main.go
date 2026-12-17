// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Tools
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/tools/debugger"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	fm, err := fmesh.New("app", fmesh.WithUnlimitedTime()) // paused time counts against the time limit
	if err != nil {
		log.Fatal(err)
	}
	parse, err := component.New("parse",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	store, err := component.New("store",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(parse, store); err != nil {
		log.Fatal(err)
	}
	_ = parse.OutputByName("out").PipeTo(store.InputByName("in"))
	_ = parse.InputByName("in").PutPayloads("record")

	// docs:start debugger
	d, err := debugger.New(fm, debugger.WithBreakpoints(debugger.OnComponent("store")))
	if err != nil {
		log.Fatal(err)
	}
	if os.Getenv("DEBUGGER_ADDR") != "" { // e.g. localhost:8080, then open it in a browser
		go func() { log.Fatal(http.ListenAndServe(os.Getenv("DEBUGGER_ADDR"), d.Handler())) }()
	}

	ctx := context.Background()
	done := make(chan error)
	go func() {
		_, err := fm.Run(ctx) // pauses before cycle 1
		done <- err
	}()

	// The UI drives the run with the same calls.
	for {
		mode, err := d.WaitPaused(ctx)
		if err != nil {
			log.Fatal(err)
		}
		if mode == debugger.Finished {
			break
		}
		s := d.Snapshot()
		fmt.Println("paused before cycle", s.Cycle, "hit:", s.Hit)
		d.Continue() // or d.Step()
	}
	fmt.Println("run error:", <-done)
	// docs:end debugger
	// docs:end body
}
