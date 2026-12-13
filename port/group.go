package port

import (
	"slices"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/meta"
)

// portSlice hides the embedded field name so it cannot be reached or
// reassigned from outside; only the base's exported read methods promote.
type portSlice = collection.Slice[*Port]

// Group is a read-only list of ports: a port's pipes, or a selection of a
// collection (ByNames, Filter). It can carry the same port more than once (a
// pair piped twice), has no lookup by name, and never changes which component a
// port belongs to.
type Group struct {
	portSlice
	meta *meta.Meta
}

// newGroup creates an empty group.
func newGroup() *Group {
	return &Group{
		meta: meta.New(),
	}
}

// newInputGroup creates a group of input ports with the given names.
func newInputGroup(names ...string) *Group {
	return newGroupOfDirection(DirectionIn, names...)
}

// newOutputGroup creates a group of output ports with the given names.
func newOutputGroup(names ...string) *Group {
	return newGroupOfDirection(DirectionOut, names...)
}

func newGroupOfDirection(direction Direction, names ...string) *Group {
	ports := make([]*Port, len(names))
	for i, name := range names {
		ports[i], _ = newPort(direction, name) // no opts, never fails
	}
	return newGroup().setPorts(ports)
}

func (g *Group) raw() []*Port { return collection.Items(&g.portSlice) }

// Meta returns the group's own metadata store.
func (g *Group) Meta() *meta.Meta { return g.meta }

// add appends ports to the group in place. Internal use only; always succeeds.
func (g *Group) add(ports ...*Port) {
	collection.AppendItems(&g.portSlice, ports...)
}

// removeLast drops the last occurrence of p, by identity, and does nothing when
// p is absent. Internal use only: it undoes the add of a pipe whose hook failed,
// even if that hook changed the group in between.
func (g *Group) removeLast(p *Port) {
	ports := g.raw()
	for i, q := range slices.Backward(ports) {
		if q == p {
			g.setPorts(slices.Delete(slices.Clone(ports), i, i+1))
			return
		}
	}
}

func (g *Group) setPorts(ports []*Port) *Group {
	collection.SetItems(&g.portSlice, ports)
	return g
}

// Filter returns a new group with ports that match the predicate.
func (g *Group) Filter(predicate Predicate) *Group {
	filtered := newGroup()
	for _, port := range g.raw() {
		if predicate(port) {
			filtered.add(port)
		}
	}
	return filtered
}

// AllHaveSignals reports whether every port in the group has signals. True for
// an empty group.
func (g *Group) AllHaveSignals() bool {
	return g.Every(func(p *Port) bool { return p.HasSignals() })
}

// AnyHasSignals reports whether at least one port in the group has signals.
func (g *Group) AnyHasSignals() bool {
	return g.Any(func(p *Port) bool { return p.HasSignals() })
}
