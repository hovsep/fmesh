package signal

import (
	"iter"
	"slices"
	"sync/atomic"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/meta"
)

// signalSlice hides the embedded field name so it cannot be reached or
// reassigned from outside; only the base's exported read methods promote.
type signalSlice = collection.Slice[*Signal]

// Group represents an ordered list of signals.
// Like Signal it is copy-on-write: no slot a group can see is ever written
// after construction; every mutator builds a new group. Appending (With,
// WithPayloads, Join) may write past the receiver's length into spare
// capacity of a shared array, see appendShared.
type Group struct {
	signalSlice
	// ext is nil for most groups. Keeping meta and the append counter behind
	// one pointer holds Group at 32 bytes.
	ext *groupExt
}

// groupExt holds what few groups need. An ext is shared only by groups that
// view one backing array and came from appendShared, and those carry no
// metadata, so meta is never shared. Only claimed is written after creation.
type groupExt struct {
	meta *meta.Meta
	// claimed is the length of the backing array prefix some group already
	// uses. A group may append in place only when it ends exactly there and
	// moves the counter with a CAS. Zero on an ext that is not appendable: a
	// non-empty group never matches it, and empty groups never append in place.
	claimed atomic.Int64
}

func (g *Group) groupMeta() *meta.Meta {
	if g.ext == nil {
		return nil
	}
	return g.ext.meta
}

// withGroupMeta returns g with m as its own metadata. g must be freshly built
// and not yet visible to anyone, and its ext must be nil: the new ext is not
// appendable, so no other group ever shares it.
func (g *Group) withGroupMeta(m *meta.Meta) *Group {
	if m != nil {
		g.ext = &groupExt{meta: m}
	}
	return g
}

func newGroupFromSignals(signals []*Signal) *Group {
	return adoptSignals(slices.Clone(signals))
}

// adoptSignals wraps a slice the caller just built and will not touch again.
func adoptSignals(signals []*Signal) *Group {
	g := &Group{}
	g.replace(signals)
	return g
}

// NewGroup creates a new group from the given payloads.
func NewGroup(payloads ...any) *Group {
	signals := make([]*Signal, len(payloads))
	for i, payload := range payloads {
		signals[i] = New(payload)
	}
	return adoptSignals(signals)
}

// raw and replace are the only touchpoints with the backing slice; Group is
// copy-on-write, so raw's result is never mutated.
func (g *Group) raw() []*Signal { return collection.Items(&g.signalSlice) }

func (g *Group) replace(items []*Signal) { collection.SetItems(&g.signalSlice, items) }

// Meta returns a copy of the group's own metadata. Group is copy-on-write:
// mutate via WithMeta, which returns a new group — matching Signal.Meta.
func (g *Group) Meta() *meta.Meta { return g.groupMeta().Clone() }

// WithMeta adds or updates one metadata entry on the group itself and returns a new group.
func (g *Group) WithMeta[T meta.Value](key string, value T) *Group {
	return newGroupFromSignals(g.raw()).withGroupMeta(g.groupMeta().Clone().Set(key, value))
}

// copyGroupMeta copies the group's own metadata into dst.
func copyGroupMeta(src, dst *Group) *Group {
	return dst.withGroupMeta(src.groupMeta().Clone())
}

// WithMetaOnEach returns a new group with the entry set on each signal.
// The group's own metadata is preserved on the returned group.
func (g *Group) WithMetaOnEach[T meta.Value](key string, value T) *Group {
	return copyGroupMeta(g, g.Map(func(s *Signal) *Signal {
		return s.WithMeta(key, value)
	}))
}

// WithoutMetaOnEach returns a new group with the entries removed from each signal.
// The group's own metadata is preserved on the returned group.
func (g *Group) WithoutMetaOnEach(keys ...string) *Group {
	return copyGroupMeta(g, g.Map(func(s *Signal) *Signal {
		return s.WithoutMeta(keys...)
	}))
}

// ContainsPayload reports whether any signal's payload equals the given value.
// T must be comparable, so a slice or map argument does not compile — use Any
// with your own comparison for those. A nil payload is found with ContainsPayload[any](nil).
func (g *Group) ContainsPayload[T comparable](payload T) bool {
	target := any(payload)
	for _, sig := range g.raw() {
		if sig.Payload() == target {
			return true
		}
	}
	return false
}

// FirstPayload returns the payload of the first signal with error handling.
func (g *Group) FirstPayload() (any, error) {
	first := g.First()
	if first == nil {
		return nil, ErrNoSignalsInGroup
	}
	return first.Payload(), nil
}

// FirstPayloadOrDefault returns the first signal's payload as T, or the default
// when the group is empty or the payload is missing or of another type. T is
// inferred from the default; FirstPayloadOrDefault[any](x) accepts any payload.
func (g *Group) FirstPayloadOrDefault[T any](defaultValue T) T {
	return g.First().PayloadOrDefault(defaultValue)
}

// FirstPayloadOrNil returns the payload of the first signal or nil.
func (g *Group) FirstPayloadOrNil() any {
	return g.FirstPayloadOrDefault[any](nil)
}

// FirstAs returns the first signal's payload as T. An empty group is
// ErrNoSignalsInGroup; a payload of another type is the error As reports.
func (g *Group) FirstAs[T any]() (T, error) {
	first := g.First()
	if first == nil {
		var zero T
		return zero, ErrNoSignalsInGroup
	}
	return first.As[T]()
}

// Payloads returns an iterator over the payloads of the signals, in order.
// Use slices.Collect(g.Payloads()) for a slice.
func (g *Group) Payloads() iter.Seq[any] {
	return func(yield func(any) bool) {
		for _, sig := range g.raw() {
			if !yield(sig.Payload()) {
				return
			}
		}
	}
}

// With returns a new group with the given signals appended. The receiver is never modified.
// Nil signals are silently skipped.
//
// Appending one signal at a time is amortized O(1): see appendShared.
func (g *Group) With(signals ...*Signal) *Group {
	if slices.Contains(signals, nil) {
		signals = slices.DeleteFunc(slices.Clone(signals), func(s *Signal) bool { return s == nil })
	}
	return g.appendShared(signals)
}

// WithPayloads returns a new group with signals created from the given payloads appended.
func (g *Group) WithPayloads(payloads ...any) *Group {
	signals := make([]*Signal, len(payloads))
	for i, p := range payloads {
		signals[i] = New(p)
	}
	if g.IsEmpty() {
		return adoptSignals(signals) // already a fresh, exact-size slice
	}
	return g.appendShared(signals)
}

// Join returns a new group containing signals from both groups. A nil other is
// treated as empty, matching With's treatment of nil signals.
func (g *Group) Join(other *Group) *Group {
	if other == nil {
		return g.appendShared(nil)
	}
	return g.appendShared(other.raw())
}

// appendShared returns a group of g's signals followed by add, which it does
// not retain. The receiver is never modified.
//
// Copy-on-write by copying the whole slice on every append makes n appends
// O(n²). Instead, groups built by appending share one backing array with
// spare capacity and one counter of how much of it is claimed. When g ends
// exactly at the claimed length (it is the tip) and wins the CAS that moves
// the counter, add is written into slots no group can see yet. Otherwise, for
// example on a second append to the same older group, it copies into a new
// array with doubled capacity, as plain copy-on-write does.
//
// Every slot is written once, by the one appender that claimed it, and every
// group reads only slots below its own length, so no group ever sees a change.
// Concurrent appends to one group are safe: one wins the CAS, the rest copy.
// A tip append that is then dropped (a refused port put, an abandoned branch)
// leaves its signals in the slack, unreadable but kept alive until the array
// is dropped.
func (g *Group) appendShared(add []*Signal) *Group {
	items := g.raw()
	n := len(items)
	if len(add) == 0 {
		// Same slots, no ext: a group without a counter never appends in
		// place, so sharing the array is safe.
		return adoptSignals(items)
	}
	if n == 0 {
		// Exact size: most ports hold one batch per cycle, so slack would cost
		// them memory and nothing else.
		return newGroupFromSignals(add)
	}
	if ext := g.ext; ext != nil && cap(items)-n >= len(add) &&
		ext.claimed.CompareAndSwap(int64(n), int64(n+len(add))) {
		next := &Group{ext: ext}
		next.replace(append(items, add...))
		return next
	}
	// Capping items at n makes Grow copy. It uses append's growth policy for
	// the slack (about 2x for small arrays, less for large ones, close to
	// exact for one big batch), with room for at least 4 signals so short
	// groups do not regrow on every append.
	grown := append(slices.Grow(items[:n:n], max(len(add), 4-n)), add...)
	// Only an array with spare capacity needs a counter.
	next := &Group{ext: &groupExt{}}
	next.ext.claimed.Store(int64(len(grown)))
	next.replace(grown)
	return next
}

// Filter returns a new group with signals that pass the predicate.
func (g *Group) Filter(p Predicate) *Group {
	filtered := make([]*Signal, 0, g.Len())
	for _, s := range g.raw() {
		if p(s) {
			filtered = append(filtered, s)
		}
	}
	return adoptSignals(filtered)
}

// Map returns a new group with every signal transformed by the mapper.
// Nil mapper results are dropped.
func (g *Group) Map(m Mapper) *Group {
	mapped := make([]*Signal, 0, g.Len())
	for _, s := range g.raw() {
		if result := m(cloneSignal(s)); result != nil {
			mapped = append(mapped, result)
		}
	}
	return adoptSignals(mapped)
}

// MapIf is like Map but applies the mapper only to signals matching the predicate.
// Nil mapper results are dropped.
func (g *Group) MapIf(predicate Predicate, mapper Mapper) *Group {
	mapped := make([]*Signal, 0, g.Len())
	for _, s := range g.raw() {
		cloned := cloneSignal(s)
		if predicate(s) {
			cloned = mapper(cloned)
		}
		if cloned != nil {
			mapped = append(mapped, cloned)
		}
	}
	return adoptSignals(mapped)
}

// MapPayloads returns a new group with every payload transformed by the mapper.
func (g *Group) MapPayloads(mapper PayloadMapper) *Group {
	mapped := make([]*Signal, 0, g.Len())
	for _, s := range g.raw() {
		mapped = append(mapped, s.MapPayload(mapper))
	}
	return adoptSignals(mapped)
}

// MapPayloadsIf is like MapPayloads but applies the mapper only to signals matching the predicate.
func (g *Group) MapPayloadsIf(predicate Predicate, mapper PayloadMapper) *Group {
	mapped := make([]*Signal, g.Len())
	for i, s := range g.raw() {
		if predicate(s) {
			mapped[i] = s.MapPayload(mapper)
		} else {
			mapped[i] = cloneSignal(s)
		}
	}
	return adoptSignals(mapped)
}

// ReducePayloads folds every payload into an accumulator of type A.
func (g *Group) ReducePayloads[A any](initial A, fn func(acc A, payload any) A) A {
	acc := initial
	for _, s := range g.raw() {
		acc = fn(acc, s.Payload())
	}
	return acc
}
