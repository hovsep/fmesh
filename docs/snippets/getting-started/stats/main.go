// The quick start mesh: min, max and sum of a list of numbers, computed
// concurrently and combined by a reporter.
//
// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Getting-started
package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	ctx := context.Background()

	// docs:start mesh
	fm, err := fmesh.New("stats")
	if err != nil {
		log.Fatal(err)
	}
	// docs:end mesh

	// docs:start worker
	// worker reads every number on "in" and reduces them to one result on "out".
	worker := func(name string, reduce func([]int) int) *component.Component {
		c, err := component.New(name,
			component.WithInputs("in"),
			component.WithOutputs("out"),
			component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
				var nums []int
				for s := range this.InputByName("in").Signals().All() {
					n, err := s.As[int]() // a non-int payload is an error, not a panic
					if err != nil {
						return err
					}
					nums = append(nums, n)
				}
				return this.OutputByName("out").PutSignals(signal.New(reduce(nums)))
			}),
		)
		if err != nil {
			log.Fatal(err)
		}
		return c
	}

	minC := worker("min", slices.Min[[]int])
	maxC := worker("max", slices.Max[[]int])
	sumC := worker("sum", func(nums []int) int {
		total := 0
		for _, n := range nums {
			total += n
		}
		return total
	})
	// docs:end worker

	// docs:start source
	source, err := component.New("source",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			return port.ForwardSignals(ctx, this.InputByName("in"), this.OutputByName("out"))
		}),
	)
	// docs:end source
	if err != nil {
		log.Fatal(err)
	}

	// docs:start report
	report, err := component.New("report",
		component.WithInputs("min", "max", "sum"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			summary := fmt.Sprintf("min=%v  max=%v  sum=%v",
				this.InputByName("min").Signals().FirstPayloadOrNil(),
				this.InputByName("max").Signals().FirstPayloadOrNil(),
				this.InputByName("sum").Signals().FirstPayloadOrNil(),
			)
			return this.OutputByName("out").PutSignals(signal.New(summary))
		}),
	)
	// docs:end report
	if err != nil {
		log.Fatal(err)
	}

	// docs:start add
	if err := fm.AddComponents(source, minC, maxC, sumC, report); err != nil {
		log.Fatal(err)
	}
	// docs:end add

	// docs:start pipes
	// Fan-out: source broadcasts to all three workers.
	if err := source.OutputByName("out").PipeTo(
		minC.InputByName("in"),
		maxC.InputByName("in"),
		sumC.InputByName("in"),
	); err != nil {
		log.Fatal(err)
	}

	// Fan-in: each worker reports to its own port on the reporter.
	if err := port.MultiPipe(
		port.Pipe{From: minC.OutputByName("out"), To: report.InputByName("min")},
		port.Pipe{From: maxC.OutputByName("out"), To: report.InputByName("max")},
		port.Pipe{From: sumC.OutputByName("out"), To: report.InputByName("sum")},
	); err != nil {
		log.Fatal(err)
	}
	// docs:end pipes

	// docs:start seed
	if err := source.InputByName("in").PutPayloads(4, 8, 15, 16, 23, 42); err != nil {
		log.Fatal(err)
	}
	// docs:end seed

	// docs:start run
	ri, err := fm.Run(ctx)
	if err != nil {
		log.Fatal("mesh failed: ", err)
	}
	// docs:end run

	// docs:start result
	result := report.OutputByName("out").Signals().FirstPayloadOrDefault("")
	fmt.Println("Result:", result)
	fmt.Println("Cycles:", ri.Cycles.Len())
	// docs:end result
}
