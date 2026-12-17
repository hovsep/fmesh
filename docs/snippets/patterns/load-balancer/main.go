// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

// docs:start decl
const workers = 3

// docs:start lb
func newBalancer() *component.Component {
	lb, err := component.New("lb",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithIndexedOutputs("downstream", 0, workers-1), // to workers
		component.WithIndexedInputs("upstream", 0, workers-1),    // from workers
		component.WithInitialState(func(s component.State) { s.Set("next", 0) }),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			next := this.State().GetOrDefault("next", 0).(int)
			for sig := range this.InputByName("in").Signals().All() {
				out := fmt.Sprintf("downstream%d", next%workers)
				next++
				if err := this.OutputByName(out).PutSignals(sig); err != nil {
					return err
				}
			}
			this.State().Set("next", next)
			// Collect the workers' answers into the single output.
			for i := range workers {
				in := this.InputByName(fmt.Sprintf("upstream%d", i))
				if err := port.ForwardSignals(ctx, in, this.OutputByName("out")); err != nil {
					return err
				}
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	return lb
}

// docs:end lb

func worker(i int) *component.Component {
	name := fmt.Sprintf("worker%d", i)
	c, err := component.New(name,
		component.WithInputs("job"),
		component.WithOutputs("done"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardWithMap(ctx, this.InputByName("job"), this.OutputByName("done"),
				func(s *signal.Signal) *signal.Signal {
					return s.MapPayload(func(p any) any { return fmt.Sprint(p, " by ", name) })
				})
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

// docs:end decl

func main() {
	// docs:start body
	lb := newBalancer()
	fm, err := fmesh.New("balanced")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(lb); err != nil {
		log.Fatal(err)
	}
	for i := range workers {
		w := worker(i)
		if err := fm.AddComponents(w); err != nil {
			log.Fatal(err)
		}
		_ = lb.OutputByName(fmt.Sprintf("downstream%d", i)).PipeTo(w.InputByName("job"))
		_ = w.OutputByName("done").PipeTo(lb.InputByName(fmt.Sprintf("upstream%d", i)))
	}

	_ = lb.InputByName("in").PutPayloads("job1", "job2", "job3", "job4")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	for p := range lb.OutputByName("out").Signals().Payloads() {
		fmt.Println(p)
	}
	// docs:end body
}
