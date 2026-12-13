package port

import (
	"fmt"
	"testing"
)

// Traversal happens for every component on every cycle (ClearInputs,
// FlushOutputs), and it is ordered so that runs are reproducible. These guard
// the cost of that ordering: it must stay allocation-free. A non-zero allocs/op
// here means a traversal started materializing the port list — see
// collection.Keyed.All.
func benchmarkCollection(b *testing.B, portCount int) *Collection {
	b.Helper()
	c := NewCollection("c", nil)
	for i := range portCount {
		p, err := NewInput(fmt.Sprintf("port_%03d", i))
		if err != nil {
			b.Fatal(err)
		}
		if err := c.Add(p); err != nil {
			b.Fatal(err)
		}
	}
	return c
}

func BenchmarkCollectionAll(b *testing.B) {
	for _, portCount := range []int{2, 8, 32} {
		b.Run(fmt.Sprintf("ports=%d", portCount), func(b *testing.B) {
			c := benchmarkCollection(b, portCount)
			b.ReportAllocs()
			for b.Loop() {
				for p := range c.All() {
					_ = p
				}
			}
		})
	}
}
