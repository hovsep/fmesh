package component

import (
	"errors"
	"fmt"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/meta"
)

// keyedComponents hides the embedded field name so it cannot be reached or
// reassigned from outside; only the base's exported methods promote.
type keyedComponents = collection.Keyed[*Component]

// Collection is the name-indexed set of components a mesh owns. A component in
// it points back at it, which is how a component knows its mesh, and belongs to
// one collection at a time. A selection (Filter) is a read-only *Group.
// Every traversal goes in component-name order, matching port.Collection —
// see .agent/docs/design.md for the ordering guarantees this upholds.
type Collection struct {
	*keyedComponents
	meta *meta.Meta
}

// NewCollection creates an empty collection that owns its components on
// behalf of the mesh named owner: Add attaches each component to it and fails
// with ErrAlreadyInMesh for a component another mesh holds, Remove detaches.
// A mesh builds its component collection with it.
//
// locked reports whether the mesh is running. While it is, the collection and
// its components' ports and pipes cannot change: those calls fail with an
// error wrapping fmesh.ErrStructureLocked. A nil locked means never locked.
func NewCollection(owner string, locked func() bool) *Collection {
	c := &Collection{meta: meta.New()}
	c.keyedComponents = collection.NewKeyed[*Component]("component", collection.Ownership[*Component]{
		Name: owner,
		OwnerOf: func(comp *Component) (string, bool) {
			if comp.owner == nil {
				return "", false
			}
			return comp.owner.ownerName(), true
		},
		Attach:   func(comp *Component) { comp.owner = c },
		Detach:   func(comp *Component) { comp.detachFromMesh() },
		ErrOwned: ErrAlreadyInMesh,
		Locked:   locked,
	})
	return c
}

// Meta returns the collection's own metadata store.
func (c *Collection) Meta() *meta.Meta { return c.meta }

// Remove deletes components by name. Names that match nothing are ignored.
//
// It unpipes every pipe into or out of a removed component, pipes between two
// removed components included (their unpipe hooks run, and their errors are
// joined and returned once the components are removed), and detaches the
// component: it belongs to no mesh, drops the mesh's logger and keeps its
// ports, signals and state. While its mesh runs it
// fails with fmesh.ErrStructureLocked, removing nothing.
func (c *Collection) Remove(names ...string) error {
	if c.locked() || len(names) == 0 {
		return c.keyedComponents.Remove(names...) // reports the lock
	}
	// Only unpipe hooks can fail here: a component of this unlocked mesh cannot
	// be piped to a running one, since the structure check of that mesh's Run
	// rejects pipes that leave it, and PipeTo refuses while it runs.
	var unpipeErrs []error
	for _, name := range names {
		if comp := c.ByName(name); comp != nil {
			unpipeErrs = append(unpipeErrs, comp.dropPipes())
		}
	}
	if err := c.keyedComponents.Remove(names...); err != nil {
		return err
	}
	if err := errors.Join(unpipeErrs...); err != nil {
		return fmt.Errorf("components removed, but an unpipe hook failed: %w", err)
	}
	return nil
}

// Filter returns the components that match the predicate as a read-only group,
// in name order.
func (c *Collection) Filter(predicate Predicate) *Group {
	matched := make([]*Component, 0, c.Len())
	for comp := range c.All() {
		if predicate(comp) {
			matched = append(matched, comp)
		}
	}
	return newGroup(matched)
}

// ownerName returns the name of the mesh that owns the collection.
func (c *Collection) ownerName() string {
	return collection.OwnerName(c.keyedComponents)
}

// locked reports whether the collection's mesh is running.
func (c *Collection) locked() bool {
	return collection.IsLocked(c.keyedComponents)
}
