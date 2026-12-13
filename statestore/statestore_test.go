package statestore_test

import (
	"context"
	"encoding/gob"
	"testing"

	"github.com/hovsep/fmesh/statestore"
	"github.com/hovsep/fmesh/statestore/statestoretest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type point struct{ X, Y int }

func TestGob_RoundTrip(t *testing.T) {
	gob.Register(point{})
	codec := statestore.Gob()
	for _, v := range []any{nil, 1, 2.5, "s", true, []byte("b"), point{1, 2}} {
		b, err := codec.Marshal(v)
		require.NoError(t, err)
		got, err := codec.Unmarshal(b)
		require.NoError(t, err)
		assert.Equal(t, v, got)
	}
	_, err := codec.Marshal(func() {})
	require.Error(t, err)
	_, err = codec.Unmarshal([]byte("junk"))
	require.Error(t, err)
}

func TestJSON_RoundTrip(t *testing.T) {
	codec := statestore.JSON()
	for v, want := range map[any]any{1: 1.0, "s": "s", true: true} {
		b, err := codec.Marshal(v)
		require.NoError(t, err)
		got, err := codec.Unmarshal(b)
		require.NoError(t, err)
		assert.Equal(t, want, got, "JSON keeps the value, not the Go type")
	}
	b, err := codec.Marshal(point{1, 2})
	require.NoError(t, err)
	got, err := codec.Unmarshal(b)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"X": 1.0, "Y": 2.0}, got)
	_, err = codec.Marshal(func() {})
	require.Error(t, err)
	_, err = codec.Unmarshal([]byte("junk"))
	require.Error(t, err)
}

func TestMemoryConformance(t *testing.T) {
	statestoretest.Run(t, func(*testing.T) statestore.Store { return statestore.NewMemory() })
}

func TestMemory(t *testing.T) {
	ctx := context.Background()
	m := statestore.NewMemory()

	got, err := m.Load(ctx, "s")
	require.NoError(t, err)
	assert.Empty(t, got, "a scope never saved is empty, not an error")

	put := map[string][]byte{"a": []byte("1"), "b": []byte("2")}
	require.NoError(t, m.Save(ctx, "s", put, nil))
	put["a"][0] = 'x'
	got, err = m.Load(ctx, "s")
	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{"a": []byte("1"), "b": []byte("2")}, got, "Save copies")
	got["b"][0] = 'x'
	again, err := m.Load(ctx, "s")
	require.NoError(t, err)
	assert.Equal(t, []byte("2"), again["b"], "Load copies")

	assert.Equal(t, []string{"s"}, m.Scopes())
	require.NoError(t, m.Save(ctx, "s", nil, []string{"a", "b"}))
	assert.Empty(t, m.Scopes(), "an emptied scope is gone")
}

func TestNoop(t *testing.T) {
	ctx := context.Background()
	var s statestore.Noop
	require.NoError(t, s.Save(ctx, "s", map[string][]byte{"k": []byte("v")}, nil))
	got, err := s.Load(ctx, "s")
	require.NoError(t, err)
	assert.Empty(t, got)
}
