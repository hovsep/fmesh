package port

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/hovsep/fmesh/signal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubParent string

func (s stubParent) Name() string { return string(s) }

// walked is what the counters must agree with: the answers computed by walking
// the ports, as every collection did before it kept counters.
type walked struct {
	any, all bool
	count    int
}

func walk(c *Collection) walked {
	w := walked{all: true}
	for p := range c.All() {
		n := p.Signals().Len()
		w.count += n
		w.any = w.any || n > 0
		w.all = w.all && n > 0
	}
	return w
}

func counted(c *Collection) walked {
	return walked{any: c.AnyHasSignals(), all: c.AllHaveSignals(), count: c.SignalsCount()}
}

// adoptedInputs builds an owning collection the way a component does: add, then adopt.
func adoptedInputs(t *testing.T, names ...string) *Collection {
	t.Helper()
	c := NewCollection()
	for _, name := range names {
		p, err := NewInput(name)
		require.NoError(t, err)
		require.NoError(t, c.Add(p))
	}
	c.SetParentComponent(stubParent("c"))
	return c
}

func TestCollection_CountersFollowEveryMutation(t *testing.T) {
	ctx := context.Background()
	failing := errors.New("rejected")

	tests := []struct {
		name   string
		mutate func(t *testing.T, c *Collection)
		want   walked
	}{
		{
			name:   "fresh ports",
			mutate: func(*testing.T, *Collection) {},
			want:   walked{count: 0},
		},
		{
			name: "PutSignals and PutPayloads",
			mutate: func(t *testing.T, c *Collection) {
				require.NoError(t, c.ByName("a").PutSignals(signal.New(1), signal.New(2)))
				require.NoError(t, c.ByName("b").PutPayloads(3))
			},
			want: walked{any: true, count: 3},
		},
		{
			name: "PutSignalGroups",
			mutate: func(t *testing.T, c *Collection) {
				require.NoError(t, c.ByName("a").PutSignalGroups(signal.NewGroup(1, 2), signal.NewGroup(3)))
			},
			want: walked{any: true, count: 3},
		},
		{
			name: "every port filled",
			mutate: func(t *testing.T, c *Collection) {
				for p := range c.All() {
					require.NoError(t, p.PutPayloads(1))
				}
			},
			want: walked{any: true, all: true, count: 3},
		},
		{
			name: "Clear",
			mutate: func(t *testing.T, c *Collection) {
				require.NoError(t, c.ByName("a").PutPayloads(1, 2))
				require.NoError(t, c.ByName("b").PutPayloads(3))
				require.NoError(t, c.ByName("a").Clear(ctx))
			},
			want: walked{any: true, count: 1},
		},
		{
			name: "Flush fills the destination",
			mutate: func(t *testing.T, c *Collection) {
				out, err := NewOutput("out")
				require.NoError(t, err)
				require.NoError(t, out.PipeTo(c.ByName("a"), c.ByName("c")))
				require.NoError(t, out.PutPayloads(1, 2))
				require.NoError(t, out.Flush(ctx))
			},
			want: walked{any: true, count: 4},
		},
		{
			name: "ForwardSignals",
			mutate: func(t *testing.T, c *Collection) {
				require.NoError(t, c.ByName("a").PutPayloads(1, 2))
				require.NoError(t, ForwardSignals(ctx, c.ByName("a"), c.ByName("b")))
			},
			want: walked{any: true, count: 4},
		},
		{
			// The rollback goes through the same write as the put, so it undoes the count too.
			name: "put rolled back by a failing OnSignalsAdded hook",
			mutate: func(t *testing.T, c *Collection) {
				require.NoError(t, c.ByName("a").PutPayloads(1))
				c.ByName("b").SetupHooks(func(h *Hooks) {
					h.OnSignalsAdded(func(context.Context, *SignalsAddedContext) error { return failing })
				})
				require.ErrorIs(t, c.ByName("b").PutPayloads(2, 3), failing)
			},
			want: walked{any: true, count: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := adoptedInputs(t, "a", "b", "c")
			tt.mutate(t, c)
			require.True(t, c.counting)
			assert.Equal(t, tt.want, walk(c), "fixture")
			assert.Equal(t, tt.want, counted(c))
		})
	}
}

func TestCollection_CounterOwnership(t *testing.T) {
	t.Run("ports holding signals are counted from adoption", func(t *testing.T) {
		c := NewCollection()
		p, err := NewInput("a")
		require.NoError(t, err)
		require.NoError(t, p.PutPayloads(1, 2))
		require.NoError(t, c.Add(p))
		c.SetParentComponent(stubParent("c"))

		assert.Equal(t, walked{any: true, all: true, count: 2}, counted(c))
	})

	t.Run("adopting twice counts once", func(t *testing.T) {
		c := adoptedInputs(t, "a")
		require.NoError(t, c.ByName("a").PutPayloads(1))
		c.SetParentComponent(stubParent("c"))

		assert.Equal(t, 1, c.SignalsCount())
	})

	t.Run("a port added after adoption is counted", func(t *testing.T) {
		c := adoptedInputs(t, "a")
		p, err := NewInput("b")
		require.NoError(t, err)
		require.NoError(t, p.PutPayloads(1))
		require.NoError(t, c.Add(p))

		assert.Equal(t, walk(c), counted(c))
		assert.True(t, c.AnyHasSignals())
		assert.False(t, c.AllHaveSignals())
	})

	t.Run("a failed Add counts nothing", func(t *testing.T) {
		c := adoptedInputs(t, "a")
		dup, err := NewInput("a")
		require.NoError(t, err)
		require.NoError(t, dup.PutPayloads(1))
		require.Error(t, c.Add(dup))

		assert.Equal(t, walked{count: 0}, counted(c))
		require.NoError(t, dup.PutPayloads(2))
		assert.Equal(t, 0, c.SignalsCount(), "a port the collection rejected must not report to it")
	})

	t.Run("Remove uncounts and frees the port", func(t *testing.T) {
		c := adoptedInputs(t, "a", "b")
		removed := c.ByName("a")
		require.NoError(t, removed.PutPayloads(1, 2))
		require.NoError(t, c.ByName("b").PutPayloads(3))
		c.Remove("a", "a", "missing")

		assert.Equal(t, walked{any: true, all: true, count: 1}, counted(c))
		require.NoError(t, removed.PutPayloads(4))
		assert.Equal(t, 1, c.SignalsCount(), "a removed port must not report to its old collection")
	})

	t.Run("views compute by walking and leave the owner alone", func(t *testing.T) {
		c := adoptedInputs(t, "a", "b", "c")
		require.NoError(t, c.ByName("a").PutPayloads(1))

		byNames := c.ByNames("a", "b")
		filtered := c.Filter(func(p *Port) bool { return p.Name() != "a" })
		require.NoError(t, c.ByName("b").PutPayloads(2, 3))

		assert.False(t, byNames.counting)
		assert.False(t, filtered.counting)
		assert.Equal(t, walked{any: true, all: true, count: 3}, counted(byNames))
		assert.Equal(t, walked{any: true, count: 2}, counted(filtered))
		assert.Equal(t, walked{any: true, count: 3}, counted(c))
		assert.Equal(t, walked{count: 0}, counted(c.ByNames("c", "typo")))
	})

	// A port attached to two components (Validate reports it) has one counting
	// owner; the collection it was taken from must still answer correctly.
	t.Run("a port adopted by another collection", func(t *testing.T) {
		first := adoptedInputs(t, "a", "b")
		shared := first.ByName("a")
		require.NoError(t, shared.PutPayloads(1))

		second := NewCollection()
		require.NoError(t, second.Add(shared))
		second.SetParentComponent(stubParent("second"))
		require.NoError(t, shared.PutPayloads(2))
		require.NoError(t, first.ByName("b").PutPayloads(3))

		assert.False(t, first.counting)
		assert.True(t, second.counting)
		assert.Equal(t, walk(first), counted(first))
		assert.Equal(t, walk(second), counted(second))

		// Adopting again takes the port back; both stay right.
		first.SetParentComponent(stubParent("first"))
		require.NoError(t, shared.Clear(context.Background()))
		assert.True(t, first.counting)
		assert.False(t, second.counting)
		assert.Equal(t, walk(first), counted(first))
		assert.Equal(t, walk(second), counted(second))
	})

	// Activations write their outputs concurrently and nothing polls them per
	// cycle, so outputs are never counted, and one among inputs turns counting off.
	t.Run("output ports are walked", func(t *testing.T) {
		outputs := NewCollection()
		out, err := NewOutput("out")
		require.NoError(t, err)
		require.NoError(t, outputs.Add(out))
		outputs.SetParentComponent(stubParent("c"))
		require.NoError(t, out.PutPayloads(1))

		assert.False(t, outputs.counting)
		assert.Nil(t, out.owner)
		assert.Equal(t, walked{any: true, all: true, count: 1}, counted(outputs))

		mixed := adoptedInputs(t, "a")
		stray, err := NewOutput("stray")
		require.NoError(t, err)
		require.NoError(t, mixed.Add(stray))
		require.NoError(t, stray.PutPayloads(1))
		assert.False(t, mixed.counting)
		assert.Equal(t, walked{any: true, count: 1}, counted(mixed))
	})
}

func TestCollection_CountersUnderConcurrentWrites(t *testing.T) {
	const ports, rounds = 8, 200
	names := make([]string, ports)
	for i := range names {
		names[i] = fmt.Sprintf("p%d", i)
	}
	c := adoptedInputs(t, names...)

	// One goroutine per port, as activations write to the ports of one collection.
	var wg sync.WaitGroup
	for p := range c.All() {
		wg.Go(func() {
			for i := range rounds {
				_ = p.PutPayloads(i, i)
				if i%3 == 0 {
					_ = p.Clear(context.Background())
				}
			}
		})
	}
	wg.Wait()

	assert.Equal(t, walk(c), counted(c))
}

// counterFuzzState applies fuzz operations to c. Ports are picked by name, so a
// removed name is skipped until op 6 adds it back. other is a second component
// side that can take a port from c (op 5 with bit 5 set) until c adopts again.
type counterFuzzState struct {
	c, other *Collection
	out      *Port
	removed  int
}

// errRejected is returned by the OnSignalsAdded hook of port "d" for payloads
// divisible by 5, so puts there exercise the rollback.
var errRejected = errors.New("rejected")

func newCounterFuzzState(t *testing.T) *counterFuzzState {
	t.Helper()
	c := adoptedInputs(t, "a", "b", "c", "d")
	c.ByName("d").SetupHooks(func(h *Hooks) {
		h.OnSignalsAdded(func(_ context.Context, sc *SignalsAddedContext) error {
			if v, ok := sc.SignalsAdded[0].Payload().(int); ok && v%5 == 0 {
				return errRejected
			}
			return nil
		})
	})
	out, err := NewOutput("out")
	require.NoError(t, err)
	require.NoError(t, out.PipeTo(c.ByName("a"), c.ByName("d")))
	return &counterFuzzState{c: c, other: NewCollection(), out: out}
}

// put reports any error other than the rejection by port "d".
func put(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, errRejected) {
		require.NoError(t, err)
	}
}

func (st *counterFuzzState) apply(t *testing.T, i int, op byte) {
	t.Helper()
	ctx := context.Background()
	name := string(rune('a' + int(op>>3)%4))
	p := st.c.ByName(name)
	switch op % 8 {
	case 0:
		if p != nil {
			put(t, p.PutPayloads(i))
		}
	case 1:
		if p != nil {
			put(t, p.PutSignalGroups(signal.NewGroup(i+1), signal.NewGroup(i, i)))
		}
	case 2:
		if p != nil {
			require.NoError(t, p.Clear(ctx))
		}
	case 3:
		require.NoError(t, st.out.PutPayloads(i, i+1))
	case 4:
		// Flush to a removed port still writes it; only the counts matter.
		put(t, st.out.Flush(ctx))
	case 5:
		st.moveOwnership(name, p, op&32 != 0)
	case 6:
		if p == nil {
			st.addBack(t, name, i+1)
		}
	case 7:
		st.forwardToC(t, p)
	}
}

// forwardToC copies p's signals to port "c", never into itself: doubling a
// port per op grows it without bound.
func (st *counterFuzzState) forwardToC(t *testing.T, p *Port) {
	t.Helper()
	if q := st.c.ByName("c"); p != nil && q != nil && p != q {
		require.NoError(t, ForwardSignals(context.Background(), p, q))
	}
}

// addBack adds a fresh input port holding a signal under a removed name.
func (st *counterFuzzState) addBack(t *testing.T, name string, payload int) {
	t.Helper()
	added, err := NewInput(name)
	require.NoError(t, err)
	require.NoError(t, added.PutPayloads(payload))
	require.NoError(t, st.c.Add(added))
}

// moveOwnership removes a port from c, or lets other take it, or (when other
// already holds it) has c adopt everything again.
func (st *counterFuzzState) moveOwnership(name string, p *Port, steal bool) {
	switch {
	case p == nil:
	case !steal && st.removed < 2:
		st.c.Remove(name)
		st.other.Remove(name)
		st.removed++
	case steal && st.other.ByName(name) == nil:
		_ = st.other.Add(p)
		st.other.SetParentComponent(stubParent("other"))
	case steal:
		st.c.SetParentComponent(stubParent("c"))
	}
}

// FuzzCollectionCounters runs random puts, rejected puts, clears, flushes,
// removals and ownership moves, and checks every collection's answers against
// a walk after each step.
func FuzzCollectionCounters(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7})
	f.Add([]byte{0, 0, 0, 3, 3, 9, 13, 2})
	f.Add([]byte{5, 21, 4, 4, 6, 0, 18})
	f.Add([]byte{37, 3, 4, 37, 0, 2, 45, 37, 8})

	f.Fuzz(func(t *testing.T, ops []byte) {
		st := newCounterFuzzState(t)
		for i, op := range ops {
			st.apply(t, i, op)
			for _, c := range []*Collection{st.c, st.other} {
				if counted(c) != walk(c) {
					t.Fatalf("after op %d (%d): counters %+v, walk %+v", i, op, counted(c), walk(c))
				}
			}
		}
	})
}
