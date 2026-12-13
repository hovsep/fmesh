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

// owningInputs builds an owning collection the way a component does.
func owningInputs(t *testing.T, names ...string) *Collection {
	t.Helper()
	c := NewOwningCollection("c", nil)
	for _, name := range names {
		p, err := NewInput(name)
		require.NoError(t, err)
		require.NoError(t, c.Add(p))
	}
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
				require.NoError(t, c.ByName("b").SetupHooks(func(h *Hooks) {
					h.OnSignalsAdded(func(context.Context, *SignalsAddedContext) error { return failing })
				}))
				require.ErrorIs(t, c.ByName("b").PutPayloads(2, 3), failing)
			},
			want: walked{any: true, count: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := owningInputs(t, "a", "b", "c")
			tt.mutate(t, c)
			require.True(t, c.counting)
			assert.Equal(t, tt.want, walk(c), "fixture")
			assert.Equal(t, tt.want, counted(c))
		})
	}
}

func TestCollection_CounterOwnership(t *testing.T) {
	t.Run("ports holding signals are counted from attachment", func(t *testing.T) {
		c := NewOwningCollection("c", nil)
		p, err := NewInput("a")
		require.NoError(t, err)
		require.NoError(t, p.PutPayloads(1, 2))
		require.NoError(t, c.Add(p))

		assert.Equal(t, walked{any: true, all: true, count: 2}, counted(c))
		assert.Equal(t, "c", p.ComponentName())
	})

	t.Run("adding a held port again is refused and counts once", func(t *testing.T) {
		c := owningInputs(t, "a")
		require.NoError(t, c.ByName("a").PutPayloads(1))
		require.Error(t, c.Add(c.ByName("a")))

		assert.Equal(t, 1, c.SignalsCount())
	})

	t.Run("a port added after attachment is counted", func(t *testing.T) {
		c := owningInputs(t, "a")
		p, err := NewInput("b")
		require.NoError(t, err)
		require.NoError(t, p.PutPayloads(1))
		require.NoError(t, c.Add(p))

		assert.Equal(t, walk(c), counted(c))
		assert.True(t, c.AnyHasSignals())
		assert.False(t, c.AllHaveSignals())
	})

	t.Run("a failed Add counts nothing", func(t *testing.T) {
		c := owningInputs(t, "a")
		dup, err := NewInput("a")
		require.NoError(t, err)
		require.NoError(t, dup.PutPayloads(1))
		require.Error(t, c.Add(dup))

		assert.Equal(t, walked{count: 0}, counted(c))
		require.NoError(t, dup.PutPayloads(2))
		assert.Equal(t, 0, c.SignalsCount(), "a port the collection rejected must not report to it")
	})

	t.Run("Remove uncounts and frees the port", func(t *testing.T) {
		c := owningInputs(t, "a", "b")
		removed := c.ByName("a")
		require.NoError(t, removed.PutPayloads(1, 2))
		require.NoError(t, c.ByName("b").PutPayloads(3))
		require.NoError(t, c.Remove("a", "a", "missing"))

		assert.Equal(t, walked{any: true, all: true, count: 1}, counted(c))
		assert.Empty(t, removed.ComponentName())
		require.NoError(t, removed.PutPayloads(4))
		assert.Equal(t, 1, c.SignalsCount(), "a removed port must not report to its old collection")
	})

	t.Run("views compute by walking and leave the owner alone", func(t *testing.T) {
		c := owningInputs(t, "a", "b", "c")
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
		require.NoError(t, byNames.Remove("a"))
		assert.Equal(t, "c", c.ByName("a").ComponentName(), "a view must not detach the port")
	})

	t.Run("a port held by one component is refused by another", func(t *testing.T) {
		first := owningInputs(t, "a", "b")
		shared := first.ByName("a")
		require.NoError(t, shared.PutPayloads(1))

		second := NewOwningCollection("second", nil)
		err := second.Add(shared)
		require.ErrorIs(t, err, ErrAlreadyAttached)
		require.ErrorContains(t, err, `port "a" belongs to "c"`)
		assert.Equal(t, 0, second.Len())
		assert.Equal(t, walk(first), counted(first))

		// Once the first lets go, the second takes it and counts it.
		require.NoError(t, first.Remove("a"))
		require.NoError(t, second.Add(shared))
		require.NoError(t, shared.PutPayloads(2))
		assert.Equal(t, "second", shared.ComponentName())
		assert.True(t, second.counting)
		assert.Equal(t, walk(first), counted(first))
		assert.Equal(t, walk(second), counted(second))
	})

	// Activations write their outputs concurrently and nothing polls them per
	// cycle, so outputs are never counted, and one among inputs turns counting off.
	t.Run("output ports are walked", func(t *testing.T) {
		outputs := NewOwningCollection("c", nil)
		out, err := NewOutput("out")
		require.NoError(t, err)
		require.NoError(t, outputs.Add(out))
		require.NoError(t, out.PutPayloads(1))

		assert.False(t, outputs.counting)
		assert.Equal(t, "c", out.ComponentName())
		assert.Equal(t, walked{any: true, all: true, count: 1}, counted(outputs))

		mixed := owningInputs(t, "a")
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
	c := owningInputs(t, names...)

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
// side: a port removed from c moves there (op 5), and moves back with bit 5 set.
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
	c := owningInputs(t, "a", "b", "c", "d")
	require.NoError(t, c.ByName("d").SetupHooks(func(h *Hooks) {
		h.OnSignalsAdded(func(_ context.Context, sc *SignalsAddedContext) error {
			if v, ok := sc.SignalsAdded[0].Payload().(int); ok && v%5 == 0 {
				return errRejected
			}
			return nil
		})
	}))
	out, err := NewOutput("out")
	require.NoError(t, err)
	require.NoError(t, out.PipeTo(c.ByName("a"), c.ByName("d")))
	return &counterFuzzState{c: c, other: NewOwningCollection("other", nil), out: out}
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
		st.moveOwnership(t, name, p, op&32 != 0)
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

// moveOwnership moves a port from c to other (at most twice, so c keeps ports),
// checks that other refuses a port c still holds, or with back set moves a port
// from other back to c.
func (st *counterFuzzState) moveOwnership(t *testing.T, name string, p *Port, back bool) {
	t.Helper()
	switch {
	case back:
		if q := st.other.ByName(name); q != nil && st.c.ByName(name) == nil {
			require.NoError(t, st.other.Remove(name))
			require.NoError(t, st.c.Add(q))
		}
	case p == nil:
	case st.removed < 2:
		require.NoError(t, st.c.Remove(name))
		if st.other.ByName(name) == nil {
			require.NoError(t, st.other.Add(p))
		}
		st.removed++
	case st.other.ByName(name) == nil:
		require.ErrorIs(t, st.other.Add(p), ErrAlreadyAttached)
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
