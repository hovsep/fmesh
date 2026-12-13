package port

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/meta"
	"github.com/hovsep/fmesh/signal"
)

// keyedPorts hides the embedded field name so it cannot be reached or
// reassigned from outside; only the base's exported methods promote.
type keyedPorts = collection.Keyed[*Port]

// Collection is a port collection indexed by name; it cannot carry two ports
// with the same name. Optimized for lookups.
//
// Every traversal goes in port-name order — map order would leak into flush and
// Signals() results and break run determinism.
//
// A component's two sides are owning collections (NewOwningCollection): a port
// in one points back at it, which is how a port knows its component. A port
// belongs to one component side at a time. Every other collection is a view
// (NewCollection, ByNames, Filter) and leaves its ports' owner alone.
//
// A component's input collection keeps signal counters that its ports update
// on every change, so AnyHasSignals, AllHaveSignals and SignalsCount answer
// without walking the ports: the run loop asks them of every component in every
// cycle. Every other collection computes by iteration: outputs (written
// concurrently by activations, and not polled per cycle) and views.
type Collection struct {
	*keyedPorts
	meta *meta.Meta

	// Input ports whose counters this collection keeps; counting is set while
	// that is every port. Kept as a field so a read never touches the port list.
	// Plain fields: membership must not change while a Run activates components.
	attached int
	counting bool
	// Atomic: ports of one collection may be written from different activations.
	nonEmptyPorts atomic.Int64 // attached ports holding at least one signal
	signalsTotal  atomic.Int64 // signals across attached ports
}

// NewCollection creates an empty collection that does not own its ports: adding
// a port to it does not change the component the port belongs to.
func NewCollection() *Collection {
	return &Collection{
		keyedPorts: collection.NewKeyed[*Port]("port"),
		meta:       meta.New(),
	}
}

// NewOwningCollection creates an empty collection that owns its ports on behalf
// of the component named owner: Add attaches each port to it and fails with
// ErrAlreadyAttached for a port another component holds, Remove detaches.
// A component builds its inputs and outputs with it.
//
// locked reports whether the component's mesh is running. While it is, Add,
// Remove and PipeTo on the ports fail with an error wrapping
// fmesh.ErrStructureLocked. A nil locked means never locked.
func NewOwningCollection(owner string, locked func() bool) *Collection {
	c := &Collection{meta: meta.New()}
	c.keyedPorts = collection.NewOwningKeyed[*Port]("port", collection.Ownership[*Port]{
		Name: owner,
		OwnerOf: func(p *Port) (string, bool) {
			if p.owner == nil {
				return "", false
			}
			return p.owner.ownerName(), true
		},
		Attach:   c.attach,
		Detach:   c.detach,
		ErrOwned: ErrAlreadyAttached,
		Locked:   locked,
	})
	return c
}

// Meta returns the collection's own metadata store.
func (c *Collection) Meta() *meta.Meta { return c.meta }

// ByNames retrieves a subset of ports by their names, returning a new collection.
// Names that match no port are skipped, which makes the result vacuously ready.
// Duplicated names collapse to one lookup, because the batched Add rejects a repeated name and would add none of
// them.
func (c *Collection) ByNames(names ...string) *Collection {
	matched := make([]*Port, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if p := c.ByName(name); p != nil {
			matched = append(matched, p)
		}
	}
	selected := NewCollection()
	_ = selected.Add(matched...) // deduped above, taken from one collection — no conflict possible
	return selected
}

// AnyHasSignals returns true if at least one port in collection has signals.
func (c *Collection) AnyHasSignals() bool {
	if c.counting {
		return c.nonEmptyPorts.Load() > 0
	}
	return c.Any(func(p *Port) bool {
		return p.HasSignals()
	})
}

// AllHaveSignals returns true when all ports in the collection have signals.
func (c *Collection) AllHaveSignals() bool {
	if c.counting {
		return c.nonEmptyPorts.Load() == int64(c.attached)
	}
	return c.Every(func(p *Port) bool {
		return p.HasSignals()
	})
}

// SignalsCount returns the number of signals across all ports in the collection.
func (c *Collection) SignalsCount() int {
	if c.counting {
		return int(c.signalsTotal.Load())
	}
	total := 0
	for p := range c.All() {
		total += p.Signals().Len()
	}
	return total
}

// Add adds ports and returns an error on a name conflict, or for an owning
// collection on a port another component holds or while its mesh runs
// (fmesh.ErrStructureLocked); on error nothing is added.
func (c *Collection) Add(ports ...*Port) error {
	if err := c.keyedPorts.Add(ports...); err != nil {
		return err
	}
	c.recount()
	return nil
}

// Remove deletes ports by name. Names that match nothing are ignored.
//
// An owning collection also unpipes every pipe into or out of a removed port
// (their unpipe hooks run, and their errors are joined and returned once the
// ports are removed) and detaches the port, which then belongs to no component
// and keeps its signals. While its mesh runs it fails with
// fmesh.ErrStructureLocked, removing nothing. A view only forgets the ports.
func (c *Collection) Remove(names ...string) error {
	if !collection.IsOwning(c.keyedPorts) {
		return c.keyedPorts.Remove(names...)
	}
	if c.locked() && len(names) > 0 {
		return c.keyedPorts.Remove(names...) // reports the lock
	}
	// A pipe to a running mesh cannot be taken down, so check every far end
	// before touching anything.
	for _, name := range names {
		if p := c.ByName(name); p != nil {
			if far := p.lockedPeer(); far != nil {
				return fmt.Errorf("%w: cannot remove port %q: it is piped to %s.%s",
					collection.ErrLocked, name, far.ComponentName(), far.Name())
			}
		}
	}
	var unpipeErrs []error
	for _, name := range names {
		if p := c.ByName(name); p != nil {
			unpipeErrs = append(unpipeErrs, p.dropPipes())
		}
	}
	if err := c.keyedPorts.Remove(names...); err != nil {
		return err
	}
	c.recount()
	if err := errors.Join(unpipeErrs...); err != nil {
		return fmt.Errorf("ports removed, but an unpipe hook failed: %w", err)
	}
	return nil
}

// Signals returns all signals of all ports in the collection.
func (c *Collection) Signals() *signal.Group {
	signals := make([]*signal.Signal, 0, c.Len())
	for p := range c.All() {
		signals = slices.AppendSeq(signals, p.Signals().All())
	}
	return signal.NewGroup().With(signals...)
}

// Filter returns a new collection containing only ports that match the predicate.
func (c *Collection) Filter(predicate Predicate) *Collection {
	matched := make([]*Port, 0, c.Len())
	for port := range c.All() {
		if predicate(port) {
			matched = append(matched, port)
		}
	}
	filtered := NewCollection()
	_ = filtered.Add(matched...) // ports come from existing collection — names are unique by construction
	return filtered
}

// recount sets counting after a membership or attachment change.
func (c *Collection) recount() {
	c.counting = c.attached > 0 && c.attached == c.Len()
}

// attach makes p belong to c; an input port starts reporting to c's counters.
func (c *Collection) attach(p *Port) {
	p.owner = c
	if p.IsInput() {
		c.attached++
		c.track(0, p.signals.Len())
	}
}

// detach makes p belong to no component and takes it out of c's counters.
func (c *Collection) detach(p *Port) {
	if p.IsInput() {
		c.track(p.signals.Len(), 0)
		c.attached--
	}
	p.owner = nil
}

// track records a port of c going from before to after signals.
func (c *Collection) track(before, after int) {
	if before == after {
		return
	}
	c.signalsTotal.Add(int64(after - before))
	switch {
	case before == 0:
		c.nonEmptyPorts.Add(1)
	case after == 0:
		c.nonEmptyPorts.Add(-1)
	}
}

// ownerName returns the name of the component that owns the collection, or ""
// for a view.
func (c *Collection) ownerName() string {
	return collection.OwnerName(c.keyedPorts)
}

// locked reports whether the collection's mesh is running.
func (c *Collection) locked() bool {
	return collection.IsLocked(c.keyedPorts)
}
