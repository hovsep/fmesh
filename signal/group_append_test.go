package signal

import (
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests below pin the copy-on-write contract of appendShared: groups that
// share one backing array never see each other's appends.

func TestWith_BranchesNeverSeeEachOther(t *testing.T) {
	t.Parallel()
	base := NewGroup(1, 2).With(New(3)) // grown: has spare capacity
	a := base.With(New("a"))            // tip: appends in place
	b := base.With(New("b"))            // not the tip any more: copies
	c := a.With(New("c"))
	d := a.With(New("d")) // a is not the tip after c: copies

	assert.Equal(t, []any{1, 2, 3}, slices.Collect(base.Payloads()))
	assert.Equal(t, []any{1, 2, 3, "a"}, slices.Collect(a.Payloads()))
	assert.Equal(t, []any{1, 2, 3, "b"}, slices.Collect(b.Payloads()))
	assert.Equal(t, []any{1, 2, 3, "a", "c"}, slices.Collect(c.Payloads()))
	assert.Equal(t, []any{1, 2, 3, "a", "d"}, slices.Collect(d.Payloads()))
}

func TestWith_AppendsInPlaceAtTheTip(t *testing.T) {
	t.Parallel()
	base := NewGroup(1).With(New(2)) // grown to capacity 4
	next := base.With(New(3))
	// Same backing array: the append wrote into spare capacity.
	assert.Same(t, &base.raw()[0], &next.raw()[0])

	branch := base.With(New(4))
	assert.NotSame(t, &base.raw()[0], &branch.raw()[0], "a second append to base must copy")
	assert.Equal(t, []any{1, 2, 3}, slices.Collect(next.Payloads()))
	assert.Equal(t, []any{1, 2, 4}, slices.Collect(branch.Payloads()))
}

func TestWith_EveryAppendPathKeepsBranchesApart(t *testing.T) {
	t.Parallel()
	appends := map[string]func(g *Group, v any) *Group{
		"With":         func(g *Group, v any) *Group { return g.With(New(v)) },
		"WithPayloads": func(g *Group, v any) *Group { return g.WithPayloads(v) },
		"Join":         func(g *Group, v any) *Group { return g.Join(NewGroup(v)) },
	}
	for name, appendOne := range appends {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := appendOne(NewGroup(1), 2)
			a := appendOne(base, "a")
			b := appendOne(base, "b")
			assert.Equal(t, []any{1, 2}, slices.Collect(base.Payloads()))
			assert.Equal(t, []any{1, 2, "a"}, slices.Collect(a.Payloads()))
			assert.Equal(t, []any{1, 2, "b"}, slices.Collect(b.Payloads()))
		})
	}
}

func TestWith_DoesNotRetainArgument(t *testing.T) {
	t.Parallel()
	receivers := map[string]func() *Group{
		"empty":          func() *Group { return NewGroup() },
		"exact size":     func() *Group { return NewGroup(0) },
		"tip with slack": func() *Group { return NewGroup(0).With(New(0)).With(New(0)) },
	}
	for name, receiver := range receivers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := receiver()
			want := append(slices.Collect(g.Payloads()), 1, 2)

			args := []*Signal{New(1), New(2)}
			got := g.With(args...)
			args[0], args[1] = New("changed"), New("changed")
			assert.Equal(t, want, slices.Collect(got.Payloads()), "With kept the caller's slice")

			withNil := []*Signal{New(1), nil, New(2)}
			got = receiver().With(withNil...)
			assert.Nil(t, withNil[1], "With must not compact the caller's slice")
			withNil[0] = New("changed")
			assert.Equal(t, want, slices.Collect(got.Payloads()))
		})
	}
}

func TestWith_GroupMetaIsNeverShared(t *testing.T) {
	t.Parallel()
	grown := NewGroup(1).With(New(2))
	tagged := grown.WithMeta("k", "v")
	// tagged is a fresh copy; appending to either side leaves the other alone.
	fromTagged := tagged.With(New(3))
	fromGrown := grown.With(New(4))

	assert.Equal(t, "v", tagged.Meta().ValueOrDefault("k", ""))
	assert.False(t, grown.Meta().Has("k"))
	assert.False(t, fromGrown.Meta().Has("k"))
	assert.False(t, fromTagged.Meta().Has("k"), "With does not carry group metadata")
	assert.Equal(t, []any{1, 2, 3}, slices.Collect(fromTagged.Payloads()))
	assert.Equal(t, []any{1, 2, 4}, slices.Collect(fromGrown.Payloads()))
}

// A smoke test for -race: the window for two appenders to collide is small,
// so it does not prove the CAS, the branch tests above pin the logic.
func TestWith_ConcurrentBranches(t *testing.T) {
	t.Parallel()
	base := NewGroup(0).With(New(1))
	const workers = 64
	out := make([]*Group, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			g := base
			for j := range 100 {
				g = g.With(New(i*1000 + j))
			}
			out[i] = g
		})
	}
	wg.Wait()
	for i, g := range out {
		p := slices.Collect(g.Payloads())
		require.Len(t, p, 102)
		assert.Equal(t, []any{0, 1}, p[:2])
		for j := range 100 {
			assert.Equal(t, i*1000+j, p[2+j])
		}
	}
	assert.Equal(t, []any{0, 1}, slices.Collect(base.Payloads()))
}

// Not parallel: testing.AllocsPerRun refuses to run in a parallel test.
func TestWith_LinearAllocation(t *testing.T) {
	const n = 1 << 12
	payloads := make([]any, n)
	for i := range payloads {
		payloads[i] = i
	}
	signals := slices.Collect(NewGroup(payloads...).All())
	var g *Group
	allocs := testing.AllocsPerRun(1, func() {
		g = NewGroup()
		for _, s := range signals {
			g = g.With(s)
		}
	})
	require.Equal(t, n, g.Len())
	// One group per append, plus a grown array and its counter about log2(n)
	// times in all. Copying the slice on every append would cost 2n.
	assert.Less(t, allocs, float64(n+64))
}

func TestGroup_Size(t *testing.T) {
	t.Parallel()
	// Group is allocated on every copy-on-write step: a slice header and one
	// pointer, 32 bytes on 64-bit. One more field would move it to the 48-byte
	// size class.
	word := reflect.TypeFor[uintptr]().Size()
	assert.Equal(t, 4*word, reflect.TypeFor[Group]().Size())
}
