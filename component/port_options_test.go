package component

import (
	"context"
	"errors"
	"testing"

	"github.com/hovsep/fmesh/port"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// intsOnly is a port plugin that rejects any non-int payload.
type intsOnly struct{}

func (intsOnly) Name() string { return "ints" }

func (intsOnly) Init(p *port.Port) error {
	return p.SetupHooks(func(h *port.Hooks) {
		h.OnSignalsAdded(func(_ context.Context, sc *port.SignalsAddedContext) error {
			for _, s := range sc.SignalsAdded {
				if _, ok := s.Payload().(int); !ok {
					return errors.New("not an int")
				}
			}
			return nil
		})
	})
}

func failingPortOption(*port.Port) error { return errors.New("bad option") }

func TestComponent_PortOptions(t *testing.T) {
	guarded := []port.Option{port.WithDescription("ints only"), port.WithPlugins(intsOnly{})}

	// requireGuarded checks that every named port got the options and that the
	// plugin's hook sees the owning component.
	requireGuarded := func(t *testing.T, ports *port.Collection, names ...string) {
		t.Helper()
		require.Equal(t, len(names), ports.Len())
		for _, name := range names {
			p := ports.ByName(name)
			require.NotNil(t, p, name)
			assert.Equal(t, "ints only", p.Description())
			assert.True(t, p.HasPlugin("ints"))
			assert.Equal(t, "c", p.ComponentName())
			require.NoError(t, p.PutPayloads(1))
			require.Error(t, p.PutPayloads("x"))
		}
	}

	t.Run("WithInput and WithOutput", func(t *testing.T) {
		c, err := New("c",
			WithInput("in", guarded...),
			WithOutput("out", guarded...),
			WithInputs("plain"),
		)
		require.NoError(t, err)
		requireGuarded(t, c.Outputs(), "out")
		assert.False(t, c.InputByName("plain").HasPlugin("ints"))
		assert.True(t, c.InputByName("in").HasPlugin("ints"))
	})

	t.Run("WithInput without options is WithInputs with one name", func(t *testing.T) {
		c, err := New("c", WithInput("in"))
		require.NoError(t, err)
		assert.Equal(t, 1, c.Inputs().Len())
		assert.Empty(t, c.InputByName("in").Description())
	})

	t.Run("AddInput and AddOutput", func(t *testing.T) {
		c := mustNew("c")
		require.NoError(t, c.AddInput("in", guarded...))
		require.NoError(t, c.AddOutput("out", guarded...))
		requireGuarded(t, c.Inputs(), "in")
		requireGuarded(t, c.Outputs(), "out")
	})

	t.Run("indexed ports share the options", func(t *testing.T) {
		c, err := New("c",
			WithIndexedInputs("i", 1, 2, guarded...),
			WithIndexedOutputs("o", 1, 2, guarded...),
		)
		require.NoError(t, err)
		requireGuarded(t, c.Inputs(), "i1", "i2")
		requireGuarded(t, c.Outputs(), "o1", "o2")

		require.NoError(t, c.AddIndexedInputs("j", 1, 2, guarded...))
		require.NoError(t, c.AddIndexedOutputs("p", 1, 2, guarded...))
		assert.True(t, c.InputByName("j2").HasPlugin("ints"))
		assert.True(t, c.OutputByName("p2").HasPlugin("ints"))
	})

	t.Run("a failing port option fails and adds nothing", func(t *testing.T) {
		c, err := New("c", WithInput("in", failingPortOption))
		require.ErrorContains(t, err, `failed to create input port "in"`)
		require.ErrorContains(t, err, "bad option")
		assert.Nil(t, c)

		c = mustNew("c")
		require.ErrorContains(t, c.AddOutput("out", failingPortOption), "bad option")
		require.ErrorContains(t, c.AddIndexedInputs("i", 1, 3, failingPortOption), "bad option")
		assert.Zero(t, c.Inputs().Len())
		assert.Zero(t, c.Outputs().Len())
	})

	t.Run("a duplicate name fails", func(t *testing.T) {
		c, err := New("c", WithInputs("in"), WithInput("in", guarded...))
		require.ErrorContains(t, err, `port "in" already exists`)
		assert.Nil(t, c)
	})

	t.Run("RemoveInputs and RemoveIndexedInputs undo them", func(t *testing.T) {
		c, err := New("c", WithInput("in", guarded...), WithIndexedInputs("i", 1, 2, guarded...))
		require.NoError(t, err)
		require.NoError(t, c.RemoveInputs("in"))
		require.NoError(t, c.RemoveIndexedInputs("i", 1, 2))
		assert.Zero(t, c.Inputs().Len())
	})
}
