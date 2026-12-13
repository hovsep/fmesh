package fmesh_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

// chain builds a -> b -> c, all forwarding, in a mesh with a debug logger.
func chain(t *testing.T, log *bytes.Buffer) (fm *fmesh.FMesh, cs map[string]*component.Component) {
	t.Helper()
	fm = mustMesh(t, "chain", fmesh.WithLogger(slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	cs = map[string]*component.Component{}
	for _, name := range []string{"a", "b", "c"} {
		cs[name] = mustComponent(t, name, func(_ context.Context, this *component.Component) error {
			return this.OutputByName("out").PutSignalGroups(this.InputByName("in").Signals())
		})
	}
	require.NoError(t, fm.AddComponents(cs["a"], cs["b"], cs["c"]))
	require.NoError(t, cs["a"].OutputByName("out").PipeTo(cs["b"].InputByName("in")))
	require.NoError(t, cs["b"].OutputByName("out").PipeTo(cs["c"].InputByName("in")))
	return fm, cs
}

func TestRemoveComponents(t *testing.T) {
	t.Run("unpipes both directions and detaches", func(t *testing.T) {
		var log bytes.Buffer
		fm, cs := chain(t, &log)
		b := cs["b"]
		require.NoError(t, b.InputByName("in").PutPayloads(1))

		require.NoError(t, fm.RemoveComponents("b"))
		assert.Nil(t, fm.ComponentByName("b"))
		assert.Empty(t, b.MeshName())
		assert.True(t, cs["a"].OutputByName("out").Pipes().IsEmpty())
		assert.True(t, cs["c"].InputByName("in").Pipes().IsEmpty())
		assert.True(t, b.InputByName("in").Pipes().IsEmpty())
		assert.True(t, b.OutputByName("out").Pipes().IsEmpty())
		assert.True(t, b.InputByName("in").HasSignals(), "the component keeps its signals")

		log.Reset()
		b.Logger().Info("after removal")
		assert.Empty(t, log.String(), "a removed component no longer logs through the mesh")
	})

	t.Run("pipes between removed components go too", func(t *testing.T) {
		fm, cs := chain(t, new(bytes.Buffer))
		require.NoError(t, fm.RemoveComponents("a", "b"))
		assert.True(t, cs["a"].OutputByName("out").Pipes().IsEmpty())
		assert.True(t, cs["c"].InputByName("in").Pipes().IsEmpty())
		assert.Equal(t, 1, fm.Components().Len())
	})

	t.Run("a loopback and a pair piped twice leave nothing behind", func(t *testing.T) {
		fm, cs := chain(t, new(bytes.Buffer))
		b := cs["b"]
		require.NoError(t, b.LoopbackPipe("out", "in"))
		require.NoError(t, cs["a"].OutputByName("out").PipeTo(b.InputByName("in")))

		require.NoError(t, fm.RemoveComponents("b"))
		assert.True(t, b.InputByName("in").Pipes().IsEmpty())
		assert.True(t, b.OutputByName("out").Pipes().IsEmpty())
		assert.True(t, cs["a"].OutputByName("out").Pipes().IsEmpty())
		assert.True(t, cs["c"].InputByName("in").Pipes().IsEmpty())
		assert.False(t, b.Inputs().AnyHasSignals())
		require.NoError(t, b.InputByName("in").PutPayloads(1))
		assert.Equal(t, 1, b.Inputs().SignalsCount(), "the counters survive the removal")
	})

	t.Run("a custom logger survives removal and a new mesh", func(t *testing.T) {
		var own, meshLog bytes.Buffer
		fm, _ := chain(t, &meshLog)
		lonely, err := component.New("lonely", component.WithInputs("in"), component.WithOutputs("out"),
			component.WithLogger(slog.New(slog.NewTextHandler(&own, nil))),
			component.WithActivationFunc(func(context.Context, *component.Component) error { return nil }))
		require.NoError(t, err)
		require.NoError(t, fm.AddComponents(lonely))
		require.NoError(t, fm.RemoveComponents("lonely"))

		other := mustMesh(t, "other", fmesh.WithLogger(slog.New(slog.NewTextHandler(&meshLog, nil))))
		require.NoError(t, other.AddComponents(lonely))
		meshLog.Reset()
		lonely.Logger().Info("still mine")
		assert.Contains(t, own.String(), "still mine")
		assert.Empty(t, meshLog.String())
	})

	t.Run("an unknown name removes nothing and fires no hook", func(t *testing.T) {
		fm, _ := chain(t, new(bytes.Buffer))
		fired := 0
		require.NoError(t, fm.SetupHooks(func(h *fmesh.Hooks) {
			h.OnComponentRemoved(func(context.Context, *fmesh.ComponentRemovedContext) error { fired++; return nil })
		}))
		require.EqualError(t, fm.RemoveComponents("a", "typo"), `failed to remove component "typo": mesh "chain" has no such component`)
		assert.Equal(t, 3, fm.Components().Len())
		assert.Zero(t, fired)
	})

	t.Run("OnComponentRemoved fires once per component, in argument order, after removal", func(t *testing.T) {
		fm, _ := chain(t, new(bytes.Buffer))
		boom := errors.New("boom")
		var seen []string
		require.NoError(t, fm.SetupHooks(func(h *fmesh.Hooks) {
			h.OnComponentRemoved(func(_ context.Context, rc *fmesh.ComponentRemovedContext) error {
				seen = append(seen, rc.Component.Name())
				assert.Empty(t, rc.Component.MeshName(), "the hook sees the detached component")
				assert.Same(t, fm, rc.FMesh)
				if rc.Component.Name() == "a" {
					return boom
				}
				return nil
			})
		}))

		err := fm.RemoveComponents("c", "a", "c")
		require.ErrorIs(t, err, boom)
		require.ErrorContains(t, err, `onComponentRemoved hook failed for component "a"`)
		assert.Equal(t, []string{"c", "a"}, seen, "c is named twice and fires once")
		assert.Equal(t, 1, fm.Components().Len(), "a failing hook leaves the components removed")
	})

	t.Run("raw Components().Remove unpipes but fires no hook", func(t *testing.T) {
		fm, cs := chain(t, new(bytes.Buffer))
		fired := 0
		require.NoError(t, fm.SetupHooks(func(h *fmesh.Hooks) {
			h.OnComponentRemoved(func(context.Context, *fmesh.ComponentRemovedContext) error { fired++; return nil })
		}))
		require.NoError(t, fm.Components().Remove("b"))
		assert.True(t, cs["a"].OutputByName("out").Pipes().IsEmpty())
		assert.Zero(t, fired)
	})

	t.Run("run, remove, add, run", func(t *testing.T) {
		fm, cs := chain(t, new(bytes.Buffer))
		var got []int
		sink := mustComponent(t, "sink", func(_ context.Context, this *component.Component) error {
			got = append(got, this.InputByName("in").Signals().FirstPayloadOrDefault(0))
			return nil
		})
		require.NoError(t, fm.AddComponents(sink))
		require.NoError(t, cs["c"].OutputByName("out").PipeTo(sink.InputByName("in")))

		require.NoError(t, cs["a"].InputByName("in").PutPayloads(1))
		_, err := fm.Run(context.Background())
		require.NoError(t, err)

		// Replace b with a component that doubles.
		require.NoError(t, fm.RemoveComponents("b"))
		doubler := mustComponent(t, "b", func(_ context.Context, this *component.Component) error {
			v := this.InputByName("in").Signals().FirstPayloadOrDefault(0)
			return this.OutputByName("out").PutPayloads(v * 2)
		})
		require.NoError(t, fm.AddComponents(doubler))
		require.NoError(t, cs["a"].OutputByName("out").PipeTo(doubler.InputByName("in")))
		require.NoError(t, doubler.OutputByName("out").PipeTo(cs["c"].InputByName("in")))

		require.NoError(t, cs["a"].InputByName("in").PutPayloads(5))
		_, err = fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, []int{1, 10}, got)

		// The removed b joins another mesh and runs there.
		other := mustMesh(t, "other")
		require.NoError(t, other.AddComponents(cs["b"]))
		assert.Equal(t, "other", cs["b"].MeshName())
		_, err = other.Run(context.Background())
		require.NoError(t, err)
	})
}
