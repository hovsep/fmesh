package port

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// intsOnly rejects any non-int payload: the shape of a typical port plugin.
type intsOnly struct{ name string }

func (p intsOnly) Name() string { return p.name }

func (p intsOnly) Init(port *Port) error {
	port.Meta().Set("plugin/"+p.name, true)
	return port.SetupHooks(func(h *Hooks) {
		h.OnSignalsAdded(func(_ context.Context, sc *SignalsAddedContext) error {
			for _, s := range sc.SignalsAdded {
				if _, ok := s.Payload().(int); !ok {
					return errors.New("not an int")
				}
			}
			return nil
		})
	})
}

// recorder notes what it saw in Init, and fails when told to.
type recorder struct {
	name string
	seen *[]string
	err  error
}

func (r recorder) Name() string { return r.name }

func (r recorder) Init(p *Port) error {
	*r.seen = append(*r.seen, r.name+":"+p.Description()+":"+p.ComponentName())
	return r.err
}

func TestPort_Plugin(t *testing.T) {
	t.Run("plugin hooks guard the port", func(t *testing.T) {
		for name, newPort := range map[string]func(string, ...Option) (*Port, error){"input": NewInput, "output": NewOutput} {
			t.Run(name, func(t *testing.T) {
				p, err := newPort("count", WithPlugins(intsOnly{name: "ints"}))
				require.NoError(t, err)
				assert.True(t, p.HasPlugin("ints"))
				assert.False(t, p.HasPlugin("nope"))
				assert.True(t, p.Meta().ValueIs("plugin/ints", true))

				require.NoError(t, p.PutPayloads(1, 2))
				require.Error(t, p.PutPayloads(3, "x"))
				assert.Equal(t, 2, p.Signals().Len(), "a rejected batch rolls back")
			})
		}
	})

	t.Run("Init runs after every option, before the port has a component", func(t *testing.T) {
		var seen []string
		_, err := NewInput("in",
			WithPlugins(recorder{name: "r", seen: &seen}),
			WithDescription("late"),
		)
		require.NoError(t, err)
		assert.Equal(t, []string{"r:late:"}, seen)
	})

	t.Run("Init runs in name order", func(t *testing.T) {
		var seen []string
		_, err := NewInput("in", WithPlugins(
			recorder{name: "b", seen: &seen},
			recorder{name: "a", seen: &seen},
		), WithPlugins(recorder{name: "c", seen: &seen}))
		require.NoError(t, err)
		assert.Equal(t, []string{"a::", "b::", "c::"}, seen)
	})

	t.Run("one plugin value initializes many ports", func(t *testing.T) {
		shared := intsOnly{name: "ints"}
		a, err := NewInput("a", WithPlugins(shared))
		require.NoError(t, err)
		b, err := NewInput("b", WithPlugins(shared))
		require.NoError(t, err)
		require.Error(t, a.PutPayloads("x"))
		require.Error(t, b.PutPayloads("x"))
	})

	t.Run("a duplicate name fails construction", func(t *testing.T) {
		p, err := NewInput("in", WithPlugins(intsOnly{name: "ints"}, intsOnly{name: "ints"}))
		require.ErrorContains(t, err, "plugin ints already registered")
		assert.Nil(t, p)
	})

	t.Run("a failing Init fails construction", func(t *testing.T) {
		var seen []string
		boom := errors.New("boom")
		p, err := NewOutput("out", WithPlugins(recorder{name: "r", seen: &seen, err: boom}))
		require.ErrorIs(t, err, boom)
		require.ErrorContains(t, err, `port "out" plugin r initialization failed`)
		assert.Nil(t, p)
	})

	t.Run("HasPlugin on a nil port panics with ErrNilPort", func(t *testing.T) {
		var p *Port
		assert.PanicsWithValue(t, ErrNilPort, func() { p.HasPlugin("x") })
	})
}
