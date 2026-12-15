package component

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGroup_Filter(t *testing.T) {
	group := newCol("c1", "c2", "c3").Filter(func(c *Component) bool { return c.Name() != "c2" })
	group.Meta().Set("k", "v")

	filtered := group.Filter(func(c *Component) bool { return c.Name() == "c3" })

	assert.Equal(t, 1, filtered.Len())
	assert.Equal(t, "c3", filtered.First().Name())
	assert.Equal(t, 2, group.Len(), "the source group is unchanged")
	// A new selection starts with its own, empty metadata.
	assert.False(t, filtered.Meta().Has("k"))
}

func TestGroup_MetaSeparation(t *testing.T) {
	col := newCol("c1")
	group := col.Filter(func(*Component) bool { return true })

	group.Meta().Set("k", "v")

	assert.False(t, col.ByName("c1").Meta().Has("k"), "the group's metadata does not reach its components")
	col.ByName("c1").Meta().Set("own", 1.0)
	assert.False(t, group.Meta().Has("own"), "a component's metadata does not reach the group")
}
