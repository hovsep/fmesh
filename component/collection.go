package component

import (
	"errors"
	"fmt"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/meta"
)

// keyedComponents is a lowercase alias, so the embedded field stays unexported.
type keyedComponents = collection.Keyed[*Component]

// Collection is the name-indexed set of components a mesh owns. A component in
// it points back at it and belongs to one collection at a time. Traversal is in
// component-name order, which keeps runs deterministic.
type Collection struct {
	*keyedComponents
	meta *meta.Meta
}

// NewCollection creates an empty collection owned by the mesh named owner.
// locked reports whether the mesh runs; while it does, the collection and its
// components' ports and pipes cannot change (fmesh.ErrStructureLocked). A nil
// locked means never locked.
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

// Remove deletes components by name, ignoring unknown names. A removed
// component is unpiped (unpipe hook errors are joined and returned) and
// detached: it drops the mesh's logger and keeps its ports, signals and state.
// While its mesh runs it fails, removing nothing.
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

func (c *Collection) ownerName() string {
	return collection.OwnerName(c.keyedComponents)
}

// locked reports whether the collection's mesh is running.
func (c *Collection) locked() bool {
	return collection.IsLocked(c.keyedComponents)
}
