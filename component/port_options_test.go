package component

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hovsep/fmesh/port"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// intsOnly is a port plugin that rejects any non-int payload. Its hook records
// the owning component, which Init cannot see.
type intsOnly struct{ owners *[]string }

func (intsOnly) Name() string { return "ints" }

func (p intsOnly) Init(pp *port.Port) error {
	return pp.SetupHooks(func(h *port.Hooks) {
		h.OnSignalsAdded(func(_ context.Context, sc *port.SignalsAddedContext) error {
			*p.owners = append(*p.owners, sc.Port.ComponentName()+"."+sc.Port.Name())
			for _, s := range sc.SignalsAdded {
				if _, ok := s.Payload().(int); !ok {
					return errors.New("not an int")
				}
			}
			return nil
		})
	})
}

// failingInit is a port plugin whose Init always fails.
type failingInit struct{}

func (failingInit) Name() string          { return "failing" }
func (failingInit) Init(*port.Port) error { return errors.New("init failed") }

// failOn is a port option that fails only for the named port, so a batch fails
// after earlier ports were already built.
func failOn(name string) port.Option {
	return func(p *port.Port) error {
		if p.Name() == name {
			return fmt.Errorf("bad option on %s", name)
		}
		return nil
	}
}

func TestComponent_PortOptions(t *testing.T) {
	tests := []struct {
		name    string
		build   func(c *Component, opts ...port.Option) error
		inputs  []string
		outputs []string
	}{
		{
			name: "WithInput and WithOutput",
			build: func(c *Component, opts ...port.Option) error {
				for _, opt := range []Option{WithInput("in", opts...), WithOutput("out", opts...)} {
					if err := opt(c); err != nil {
						return err
					}
				}
				return nil
			},
			inputs: []string{"in"}, outputs: []string{"out"},
		},
		{
			name: "AddInput and AddOutput",
			build: func(c *Component, opts ...port.Option) error {
				return errors.Join(c.AddInput("in", opts...), c.AddOutput("out", opts...))
			},
			inputs: []string{"in"}, outputs: []string{"out"},
		},
		{
			name: "WithIndexedInputs and WithIndexedOutputs",
			build: func(c *Component, opts ...port.Option) error {
				return errors.Join(WithIndexedInputs("i", 1, 2, opts...)(c), WithIndexedOutputs("o", 1, 2, opts...)(c))
			},
			inputs: []string{"i1", "i2"}, outputs: []string{"o1", "o2"},
		},
		{
			name: "AddIndexedInputs and AddIndexedOutputs",
			build: func(c *Component, opts ...port.Option) error {
				return errors.Join(c.AddIndexedInputs("i", 1, 2, opts...), c.AddIndexedOutputs("o", 1, 2, opts...))
			},
			inputs: []string{"i1", "i2"}, outputs: []string{"o1", "o2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var owners []string
			c := mustNew("c")
			require.NoError(t, tt.build(c, port.WithDescription("ints only"), port.WithPlugins(intsOnly{owners: &owners})))
			require.Equal(t, len(tt.inputs), c.Inputs().Len())
			require.Equal(t, len(tt.outputs), c.Outputs().Len())

			var want []string
			ports := make([]*port.Port, 0, len(tt.inputs)+len(tt.outputs))
			for _, name := range tt.inputs {
				ports = append(ports, c.InputByName(name))
			}
			for _, name := range tt.outputs {
				ports = append(ports, c.OutputByName(name))
			}
			for _, p := range ports {
				assert.Equal(t, "ints only", p.Description(), p.Name())
				assert.True(t, p.HasPlugin("ints"), p.Name())
				require.NoError(t, p.PutPayloads(1))
				require.Error(t, p.PutPayloads("x"))
				assert.Equal(t, 1, p.Signals().Len(), "a rejected batch rolls back")
				want = append(want, "c."+p.Name(), "c."+p.Name())
			}
			assert.Equal(t, want, owners, "the plugin's hook sees the owning component")
		})
	}

	t.Run("a failing port option adds nothing", func(t *testing.T) {
		c, err := New("c", WithInput("in", failOn("in")))
		require.ErrorContains(t, err, `failed to create input port "in"`)
		require.ErrorContains(t, err, "bad option on in")
		assert.Nil(t, c)

		c = mustNew("c")
		require.ErrorContains(t, c.AddOutput("out", failOn("out")), "bad option on out")
		require.ErrorContains(t, c.AddIndexedInputs("i", 1, 3, failOn("i2")), "bad option on i2")
		require.ErrorContains(t, c.AddIndexedOutputs("o", 1, 3, failOn("o3")), "bad option on o3")
		assert.Zero(t, c.Inputs().Len(), "i1 was built but never attached")
		assert.Zero(t, c.Outputs().Len())
	})

	t.Run("a failing port plugin fails the component", func(t *testing.T) {
		c, err := New("c", WithInput("in", port.WithPlugins(failingInit{})))
		require.ErrorContains(t, err, `port "in" plugin failing initialization failed: init failed`)
		assert.Nil(t, c)
	})

	t.Run("a duplicate name fails", func(t *testing.T) {
		c, err := New("c", WithInputs("in"), WithInput("in", port.WithDescription("again")))
		require.ErrorContains(t, err, `port "in" already exists`)
		assert.Nil(t, c)
	})

	t.Run("RemoveInputs and RemoveIndexedInputs undo them", func(t *testing.T) {
		c, err := New("c", WithInput("in", port.WithDescription("d")), WithIndexedInputs("i", 1, 2, port.WithDescription("d")))
		require.NoError(t, err)
		require.NoError(t, c.RemoveInputs("in"))
		require.NoError(t, c.RemoveIndexedInputs("i", 1, 2))
		assert.Zero(t, c.Inputs().Len())
	})
}
