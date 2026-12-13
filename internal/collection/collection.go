// Package collection holds the generic bases behind the group and collection
// types in signal, port, cycle and component.
package collection

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
)

// Slice is the shared read surface for slice-backed groups. It preserves
// insertion order; whether the embedding type mutates it in place or treats it
// as copy-on-write is the embedding type's contract.
type Slice[T any] struct {
	items []T
}

// Len returns the number of items.
func (s *Slice[T]) Len() int {
	return len(s.items)
}

// IsEmpty returns true when there are no items.
func (s *Slice[T]) IsEmpty() bool {
	return s.Len() == 0
}

// All returns an iterator over the items in insertion order. It allocates
// nothing; use slices.Collect(s.All()) for an independent slice. A loop body
// must not add to a mutating group it is ranging over.
func (s *Slice[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, item := range s.items {
			if !yield(item) {
				return
			}
		}
	}
}

// First returns the first item, or the zero value if empty.
func (s *Slice[T]) First() T {
	if s.IsEmpty() {
		var zero T
		return zero
	}
	return s.items[0]
}

// Last returns the last item, or the zero value if empty.
func (s *Slice[T]) Last() T {
	if s.IsEmpty() {
		var zero T
		return zero
	}
	return s.items[len(s.items)-1]
}

// Any returns true if at least one item matches the predicate.
func (s *Slice[T]) Any(pred func(T) bool) bool {
	return slices.ContainsFunc(s.items, pred)
}

// Every returns true if all items match the predicate, or the collection is
// empty.
func (s *Slice[T]) Every(pred func(T) bool) bool {
	for _, item := range s.items {
		if !pred(item) {
			return false
		}
	}
	return true
}

// Count returns the number of items that match the predicate.
func (s *Slice[T]) Count(pred func(T) bool) int {
	count := 0
	for _, item := range s.items {
		if pred(item) {
			count++
		}
	}
	return count
}

// Find returns the first item matching the predicate, or the zero value if none match.
func (s *Slice[T]) Find(pred func(T) bool) T {
	for _, item := range s.items {
		if pred(item) {
			return item
		}
	}
	var zero T
	return zero
}

// The backing-slice accessors are package functions, not methods, so they are
// not promoted onto the embedding types' public surface (a mutator would break
// copy-on-write on signal.Group).

// Items returns the live backing slice, not a clone — internal hot paths only.
// Callers on copy-on-write types must not mutate it.
func Items[T any](s *Slice[T]) []T {
	return s.items
}

// SetItems swaps the backing slice for the given one.
func SetItems[T any](s *Slice[T], items []T) {
	s.items = items
}

// AppendItems appends items to the backing slice in place.
func AppendItems[T any](s *Slice[T], items ...T) {
	s.items = append(s.items, items...)
}

// ErrLocked is returned when a collection is changed while its owner's
// mesh runs. The fmesh package exports it as ErrStructureLocked.
var ErrLocked = errors.New("mesh structure is locked while the mesh runs")

// Named is an element a Keyed collection can index.
type Named interface {
	Name() string
}

// Keyed is a name-indexed collection of uniquely named items, traversed in name
// order. It owns its items: Add links each item back to it and Remove clears
// the link, the only child-to-container link in fmesh. A selection is a Slice,
// so it cannot take an item from its owner.
type Keyed[T Named] struct {
	byName map[string]T
	// ordered holds the same items sorted by name, for traversal. It is rebuilt
	// on membership change, never lazily: reads come from activation goroutines.
	ordered []T
	// kind is the element noun used in error messages, e.g. "port".
	kind  string
	owner Ownership[T]
}

// Ownership hands a Keyed closures over its items' owner link, which the item
// types keep unexported.
type Ownership[T any] struct {
	// Name is the name of what owns the collection, such as a component.
	Name string
	// OwnerOf reports the name of the owner an item already belongs to.
	OwnerOf func(T) (owner string, owned bool)
	// Attach links the item to the collection; Detach clears the link.
	Attach func(T)
	Detach func(T)
	// ErrOwned is the sentinel Add wraps when an item already has an owner.
	ErrOwned error
	// Locked reports whether the owner's structure is frozen; Add and Remove
	// then fail with ErrLocked. Nil means never locked.
	Locked func() bool
}

// NewKeyed creates an empty collection that owns its items on behalf of owner
// (see Keyed). Its error messages call elements kind.
func NewKeyed[T Named](kind string, owner Ownership[T]) *Keyed[T] {
	return &Keyed[T]{
		byName: make(map[string]T),
		kind:   kind,
		owner:  owner,
	}
}

// IsLocked reports whether the collection's mesh is running. A function, not a
// method, so it does not promote onto the collections that embed Keyed.
func IsLocked[T Named](k *Keyed[T]) bool {
	return k.owner.Locked != nil && k.owner.Locked()
}

// OwnerName returns the name of the collection's owner. A function for the
// same reason as IsLocked.
func OwnerName[T Named](k *Keyed[T]) string {
	return k.owner.Name
}

func byName[T Named](a, b T) int {
	return strings.Compare(a.Name(), b.Name())
}

// ByName returns the item with the given name, or the zero value if absent.
func (k *Keyed[T]) ByName(name string) T {
	return k.byName[name]
}

// Add adds items. It fails, adding nothing, on a name conflict, an item that
// already has an owner, or while the collection is locked. The sorted list is
// merged in one pass and replaced, never changed in place, so a running
// traversal keeps its snapshot.
func (k *Keyed[T]) Add(items ...T) error {
	if len(items) > 0 && IsLocked(k) {
		return fmt.Errorf("%w: cannot add %s %q to %q", ErrLocked, k.kind, items[0].Name(), k.owner.Name)
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		_, exists := k.byName[item.Name()]
		_, repeated := seen[item.Name()]
		if exists || repeated {
			return fmt.Errorf("%s %q already exists", k.kind, item.Name())
		}
		seen[item.Name()] = struct{}{}
		if owner, owned := k.owner.OwnerOf(item); owned {
			return fmt.Errorf("%w: %s %q belongs to %q, remove it there first", k.owner.ErrOwned, k.kind, item.Name(), owner)
		}
	}
	for _, item := range items {
		k.byName[item.Name()] = item
		k.owner.Attach(item)
	}

	added := slices.SortedFunc(slices.Values(items), byName[T])
	merged := make([]T, 0, len(k.ordered)+len(added))
	i, j := 0, 0
	for i < len(k.ordered) && j < len(added) {
		if byName(k.ordered[i], added[j]) < 0 {
			merged = append(merged, k.ordered[i])
			i++
		} else {
			merged = append(merged, added[j])
			j++
		}
	}
	merged = append(merged, k.ordered[i:]...)
	merged = append(merged, added[j:]...)
	k.ordered = merged
	return nil
}

// Remove deletes items by name and detaches them. Names that match nothing are
// ignored. While the collection is locked it fails with ErrLocked and removes
// nothing.
func (k *Keyed[T]) Remove(names ...string) error {
	if len(names) > 0 && IsLocked(k) {
		return fmt.Errorf("%w: cannot remove %s %q from %q", ErrLocked, k.kind, names[0], k.owner.Name)
	}
	for _, name := range names {
		item, ok := k.byName[name]
		if !ok {
			continue
		}
		delete(k.byName, name)
		k.owner.Detach(item)
	}
	k.ordered = slices.DeleteFunc(slices.Clone(k.ordered), func(item T) bool {
		_, kept := k.byName[item.Name()]
		return !kept
	})
	return nil
}

// Len returns the number of items.
func (k *Keyed[T]) Len() int {
	return len(k.byName)
}

// IsEmpty returns true when there are no items.
func (k *Keyed[T]) IsEmpty() bool {
	return k.Len() == 0
}

// All returns an iterator over the items in name order. It walks the list as
// it was when ranging started, so a loop body may change the collection.
func (k *Keyed[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, item := range k.ordered {
			if !yield(item) {
				return
			}
		}
	}
}

// First returns the first item in name order, or the zero value if empty.
func (k *Keyed[T]) First() T {
	if len(k.ordered) == 0 {
		var zero T
		return zero
	}
	return k.ordered[0]
}

// Any returns true if any item matches the predicate.
func (k *Keyed[T]) Any(pred func(T) bool) bool {
	return slices.ContainsFunc(k.ordered, pred)
}

// Every returns true if all items match the predicate, or there are none.
func (k *Keyed[T]) Every(pred func(T) bool) bool {
	for _, item := range k.ordered {
		if !pred(item) {
			return false
		}
	}
	return true
}

// Count returns the number of items that match the predicate.
func (k *Keyed[T]) Count(pred func(T) bool) int {
	count := 0
	for _, item := range k.ordered {
		if pred(item) {
			count++
		}
	}
	return count
}

// Find returns the first item in name order matching the predicate, or the
// zero value.
func (k *Keyed[T]) Find(pred func(T) bool) T {
	for _, item := range k.ordered {
		if pred(item) {
			return item
		}
	}
	var zero T
	return zero
}
