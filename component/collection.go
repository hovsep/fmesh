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

// Collection is a collection of components with useful methods.
// Every traversal goes in component-name order, matching port.Collection —
// see .agent/docs/design.md for the ordering guarantees this upholds.
type Collection struct {
	*keyedComponents
	meta *meta.Meta
}

// NewCollection creates an empty collection that does not own its components:
// adding a component to it does not change the mesh the component belongs to.
func NewCollection() *Collection {
	return &Collection{
		keyedComponents: collection.NewKeyed[*Component]("component"),
		meta:            meta.New(),
	}
}

// NewOwningCollection creates an empty collection that owns its components on
// behalf of the mesh named owner: Add attaches each component to it and fails
// with ErrAlreadyInMesh for a component another mesh holds, Remove detaches.
// A mesh builds its component collection with it.
//
// locked reports whether the mesh is running. While it is, the collection and
// its components' ports and pipes cannot change: those calls fail with an
// error wrapping fmesh.ErrStructureLocked. A nil locked means never locked.
func NewOwningCollection(owner string, locked func() bool) *Collection {
	c := &Collection{meta: meta.New()}
	c.keyedComponents = collection.NewOwningKeyed[*Component]("component", collection.Ownership[*Component]{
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
// An owning collection also unpipes every pipe into or out of a removed
// component, pipes between two removed components included (their unpipe hooks
// run, and their errors are joined and returned once the components are
// removed), and detaches the component: it belongs to no mesh, drops the
// mesh's logger and keeps its ports, signals and state. While its mesh runs it
// fails with fmesh.ErrStructureLocked, removing nothing. A view only forgets
// the components.
func (c *Collection) Remove(names ...string) error {
	if !collection.IsOwning(c.keyedComponents) || c.locked() || len(names) == 0 {
		return c.keyedComponents.Remove(names...) // a view, or reports the lock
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

// Filter returns a new collection with components that match the predicate.
func (c *Collection) Filter(predicate Predicate) *Collection {
	matched := make([]*Component, 0, c.Len())
	for comp := range c.All() {
		if predicate(comp) {
			matched = append(matched, comp)
		}
	}
	filtered := NewCollection()
	_ = filtered.Add(matched...) // components come from existing collection — names are unique by construction
	return filtered
}

// ownerName returns the name of the mesh that owns the collection, or "" for a
// view.
func (c *Collection) ownerName() string {
	return collection.OwnerName(c.keyedComponents)
}

// locked reports whether the collection's mesh is running.
func (c *Collection) locked() bool {
	return collection.IsLocked(c.keyedComponents)
}
