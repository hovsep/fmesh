package signal

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

// FuzzGroupOps guards CoW and length invariants on Group: With/Filter/Map/Join return
// a new group and never mutate the receiver, nil signals in With are skipped, and the
// resulting lengths follow the documented rules.
func FuzzGroupOps(f *testing.F) {
	f.Add(0, 0)
	f.Add(3, 2)
	f.Add(50, 10)

	f.Fuzz(func(t *testing.T, nRaw, mRaw int) {
		// Bound sizes so fuzzing stays fast and can't OOM.
		n := boundSize(nRaw)
		m := boundSize(mRaw)

		g := NewGroup()
		for i := range n {
			g = g.With(New(i))
		}
		lenBefore := g.Len()
		assert.Equal(t, n, lenBefore)

		// With appends and leaves the receiver untouched.
		withOne := g.With(New(-1))
		assert.Equal(t, lenBefore, g.Len(), "With mutated receiver")
		assert.Equal(t, lenBefore+1, withOne.Len())

		// nil signals are skipped by With.
		withNil := g.With(nil, nil)
		assert.Equal(t, lenBefore, withNil.Len(), "With should skip nil signals")

		// Filter never grows the group and never mutates the receiver.
		filtered := g.Filter(func(s *Signal) bool { return s.Payload().(int)%2 == 0 })
		assert.Equal(t, lenBefore, g.Len(), "Filter mutated receiver")
		assert.LessOrEqual(t, filtered.Len(), lenBefore)

		// Map preserves length and leaves the receiver untouched.
		mapped := g.Map(func(s *Signal) *Signal { return s.WithMeta("m", "1") })
		assert.Equal(t, lenBefore, g.Len(), "Map mutated receiver")
		assert.Equal(t, lenBefore, mapped.Len())

		// Join concatenates lengths without mutating either operand.
		other := NewGroup()
		for i := range m {
			other = other.With(New(i))
		}
		joined := g.Join(other)
		assert.Equal(t, lenBefore, g.Len(), "Join mutated receiver")
		assert.Equal(t, m, other.Len(), "Join mutated argument")
		assert.Equal(t, lenBefore+m, joined.Len())
	})
}

// FuzzGroupBranches appends to random earlier versions of a group, so some
// appends land at the tip of a shared array and some copy, and checks that
// every version keeps exactly the payloads it was built with.
func FuzzGroupBranches(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 1, 2})
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{255, 3, 7, 0, 200, 1, 1, 9})

	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) > 1000 {
			ops = ops[:1000]
		}
		versions := []*Group{NewGroup()}
		want := [][]any{nil}
		// Two bytes per step: which earlier version to append to, and how.
		for i := 0; i+1 < len(ops); i += 2 {
			from := int(ops[i]) % len(versions)
			var next *Group
			added := []any{i}
			switch ops[i+1] % 5 {
			case 0, 1:
				next = versions[from].With(New(i))
			case 2:
				added = []any{i, -i}
				next = versions[from].WithPayloads(i, -i)
			case 3:
				next = versions[from].Join(NewGroup(i))
			default:
				// A group with its own metadata is a fresh copy: it must keep
				// the payloads and never append in place.
				added = nil
				next = versions[from].WithMeta("k", int64(i))
			}
			versions = append(versions, next)
			want = append(want, append(slices.Clone(want[from]), added...))
		}
		for i, g := range versions {
			assert.Equal(t, want[i], slices.Collect(g.Payloads()), "version %d changed", i)
		}
	})
}

// boundSize clamps a fuzzed count into [0, 1000].
func boundSize(v int) int {
	if v < 0 {
		v = -v
	}
	if v < 0 || v > 1000 { // v < 0 catches math.MinInt after negation
		return 1000
	}
	return v
}
