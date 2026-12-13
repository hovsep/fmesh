package port

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh/internal/collection"
)

func TestCollection_RemoveRefusesAPipeToARunningMesh(t *testing.T) {
	running := false
	ups := NewOwningCollection("up", nil)
	downs := NewOwningCollection("down", func() bool { return running })
	out, in := mustOutputPort(t, "out"), mustInputPort(t, "in")
	require.NoError(t, ups.Add(out))
	require.NoError(t, downs.Add(in))
	require.NoError(t, out.PipeTo(in))

	running = true
	err := ups.Remove("out")
	require.ErrorIs(t, err, collection.ErrLocked)
	require.ErrorContains(t, err, `cannot remove port "out": it is piped to down.in`)
	assert.Same(t, out, ups.ByName("out"), "the port stays")
	assert.Equal(t, 1, out.Pipes().Len(), "the pipe stays")
	assert.Equal(t, 1, in.Pipes().Len())

	running = false
	require.NoError(t, ups.Remove("out"))
	assert.True(t, in.Pipes().IsEmpty())
}
