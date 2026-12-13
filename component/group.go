package component

import (
	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/meta"
)

// componentSlice hides the embedded field name so it cannot be reached or
// reassigned from outside; only the base's exported read methods promote.
type componentSlice = collection.Slice[*Component]

// Group is a read-only list of components, such as a selection of a mesh's
// components (Collection.Filter). It has no Add or Remove and never changes
// which mesh a component belongs to: change membership through the mesh.
type Group struct {
	componentSlice
	meta *meta.Meta
}

// newGroup wraps components the caller just selected and will not touch again.
func newGroup(components []*Component) *Group {
	g := &Group{meta: meta.New()}
	collection.SetItems(&g.componentSlice, components)
	return g
}

// Meta returns the group's own metadata store.
func (g *Group) Meta() *meta.Meta { return g.meta }

// Filter returns a new group with the components that match the predicate.
func (g *Group) Filter(predicate Predicate) *Group {
	matched := make([]*Component, 0, g.Len())
	for comp := range g.All() {
		if predicate(comp) {
			matched = append(matched, comp)
		}
	}
	return newGroup(matched)
}
