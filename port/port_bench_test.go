package port

import (
	"context"
	"fmt"
	"strconv"
	"testing"
)

// Flush is the hottest path in the framework: every activated component flushes
// every output port on every cycle. These guard the cost of the
// OnSignalsDelivered hook, whose context struct escapes to the heap whether or
// not anything reads it. A non-zero rise in allocs/op on the no-hook variants
// means the IsEmpty guard in Flush stopped working.
func BenchmarkPortFlush(b *testing.B) {
	for _, pipes := range []int{1, 4} {
		for _, hooked := range []bool{false, true} {
			name := fmt.Sprintf("pipes=%d/hook=%t", pipes, hooked)
			b.Run(name, func(b *testing.B) {
				ctx := context.Background()
				src := mustOutput("out")
				dests := make([]*Port, pipes)
				for i := range pipes {
					dests[i] = mustInput(fmt.Sprintf("in_%d", i))
					if err := src.PipeTo(dests[i]); err != nil {
						b.Fatal(err)
					}
				}
				if hooked {
					if err := src.SetupHooks(func(hooks *Hooks) {
						hooks.OnSignalsDelivered(func(context.Context, *SignalsDeliveredContext) error {
							return nil
						})
					}); err != nil {
						b.Fatal(err)
					}
				}

				b.ReportAllocs()
				for b.Loop() {
					if err := src.PutPayloads(1, 2, 3); err != nil {
						b.Fatal(err)
					}
					if err := src.Flush(ctx); err != nil {
						b.Fatal(err)
					}
					// Nothing drains a bare port, so without this the benchmark
					// measures unbounded growth instead of one flush.
					for _, d := range dests {
						if err := d.Clear(ctx); err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	}
}

// BenchmarkPortPutOneByOne puts n signals into one port one call at a time, as
// an activation that emits in a loop does. Each put appends to the port's
// signal group, so ns/op per signal should stay flat across the sweep.
func BenchmarkPortPutOneByOne(b *testing.B) {
	for _, n := range []int{10, 100, 1_000, 10_000, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			ctx := context.Background()
			p := mustOutput("out")
			b.ReportAllocs()
			for b.Loop() {
				for i := range n {
					if err := p.PutPayloads(i); err != nil {
						b.Fatal(err)
					}
				}
				if err := p.Clear(ctx); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
