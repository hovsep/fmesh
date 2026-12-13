package fmesh_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

// lockFixture is a mesh of two components, a -> b, with a seeded so one
// cycle runs, plus a free component outside any mesh.
type lockFixture struct {
	fm      *fmesh.FMesh
	a, b    *component.Component
	outside *component.Component
}

func newLockFixture(t *testing.T, af component.ActivationFunc) *lockFixture {
	t.Helper()
	noop := func(context.Context, *component.Component) error { return nil }
	if af == nil {
		af = noop
	}
	f := &lockFixture{
		fm:      mustMesh(t, "locked"),
		a:       mustComponent(t, "a", af),
		b:       mustComponent(t, "b", noop),
		outside: mustComponent(t, "outside", noop),
	}
	require.NoError(t, f.fm.AddComponents(f.a, f.b))
	require.NoError(t, f.a.OutputByName("out").PipeTo(f.b.InputByName("in")))
	require.NoError(t, f.a.InputByName("in").PutPayloads(1))
	return f
}

func mustMesh(t *testing.T, name string, opts ...fmesh.Option) *fmesh.FMesh {
	t.Helper()
	fm, err := fmesh.New(name, opts...)
	require.NoError(t, err)
	return fm
}

func mustComponent(t *testing.T, name string, af component.ActivationFunc) *component.Component {
	t.Helper()
	c, err := component.New(name, component.WithInputs("in"), component.WithOutputs("out"),
		component.WithActivationFunc(af))
	require.NoError(t, err)
	return c
}

// shape is what a refused change must leave as it was.
type shape struct {
	components, aInputs, aOutputs, aPipes, outsidePipes int
}

func (f *lockFixture) shape() shape {
	return shape{
		components:   f.fm.Components().Len(),
		aInputs:      f.a.Inputs().Len(),
		aOutputs:     f.a.Outputs().Len(),
		aPipes:       f.a.OutputByName("out").Pipes().Len(),
		outsidePipes: f.outside.OutputByName("out").Pipes().Len(),
	}
}

// structureChanges is every call that changes a mesh's structure.
var structureChanges = []struct {
	name   string
	change func(f *lockFixture) error
}{
	{"AddComponents", func(f *lockFixture) error {
		return f.fm.AddComponents(f.outside)
	}},
	{"Components().Add", func(f *lockFixture) error { return f.fm.Components().Add(f.outside) }},
	{"Components().Remove", func(f *lockFixture) error { return f.fm.Components().Remove("b") }},
	{"RemoveComponents", func(f *lockFixture) error { return f.fm.RemoveComponents("b") }},
	{"AddInputs", func(f *lockFixture) error { return f.a.AddInputs("extra") }},
	{"AddOutputs", func(f *lockFixture) error { return f.a.AddOutputs("extra") }},
	{"AddIndexedInputs", func(f *lockFixture) error { return f.a.AddIndexedInputs("i", 1, 2) }},
	{"AddIndexedOutputs", func(f *lockFixture) error { return f.a.AddIndexedOutputs("o", 1, 2) }},
	{"AttachInputPorts", func(f *lockFixture) error { return f.a.AttachInputPorts(mustPort(port.NewInput("extra"))) }},
	{"AttachOutputPorts", func(f *lockFixture) error {
		return f.a.AttachOutputPorts(mustPort(port.NewOutput("extra")))
	}},
	{"Inputs().Add", func(f *lockFixture) error { return f.a.Inputs().Add(mustPort(port.NewInput("extra"))) }},
	{"Inputs().Remove", func(f *lockFixture) error { return f.a.Inputs().Remove("in") }},
	{"RemoveInputs", func(f *lockFixture) error { return f.a.RemoveInputs("in") }},
	{"RemoveOutputs", func(f *lockFixture) error { return f.a.RemoveOutputs("out") }},
	{"DetachInputPorts", func(f *lockFixture) error { return f.a.DetachInputPorts(f.a.InputByName("in")) }},
	{"DetachOutputPorts", func(f *lockFixture) error { return f.a.DetachOutputPorts(f.a.OutputByName("out")) }},
	{"Outputs().Remove", func(f *lockFixture) error { return f.a.Outputs().Remove("out") }},
	{"PipeTo from the mesh", func(f *lockFixture) error {
		return f.a.OutputByName("out").PipeTo(f.a.InputByName("in"))
	}},
	{"PipeTo into the mesh", func(f *lockFixture) error {
		return f.outside.OutputByName("out").PipeTo(f.b.InputByName("in"))
	}},
	{"PipeTo a free port, then into the mesh", func(f *lockFixture) error {
		return f.outside.OutputByName("out").PipeTo(mustPort(port.NewInput("free")), f.b.InputByName("in"))
	}},
	{"LoopbackPipe", func(f *lockFixture) error { return f.a.LoopbackPipe("out", "in") }},
	{"Unpipe", func(f *lockFixture) error { return f.a.OutputByName("out").Unpipe(f.b.InputByName("in")) }},
	{"FMesh.SetupHooks", func(f *lockFixture) error { return f.fm.SetupHooks(func(*fmesh.Hooks) {}) }},
	{"Component.SetupHooks", func(f *lockFixture) error { return f.a.SetupHooks(func(*component.Hooks) {}) }},
	{"Port.SetupHooks", func(f *lockFixture) error {
		return f.a.InputByName("in").SetupHooks(func(*port.Hooks) {})
	}},
}

func mustPort(p *port.Port, err error) *port.Port {
	if err != nil {
		panic(err)
	}
	return p
}

func TestStructureLock_RefusesEveryChangeWhileRunning(t *testing.T) {
	type where struct {
		name string
		// run runs the mesh with change made from one place and returns its error.
		run func(t *testing.T, f *lockFixture, change func() error) error
	}
	hook := func(register func(*fmesh.Hooks, func() error)) func(*testing.T, *lockFixture, func() error) error {
		return func(t *testing.T, f *lockFixture, change func() error) error {
			t.Helper()
			var got error
			require.NoError(t, f.fm.SetupHooks(func(h *fmesh.Hooks) { register(h, func() error { got = change(); return nil }) }))
			_, err := f.fm.Run(context.Background())
			require.NoError(t, err)
			return got
		}
	}
	places := []where{
		{"activation", nil}, // built per case: the fixture takes the activation function
		{"BeforeRun", hook(func(h *fmesh.Hooks, fn func() error) {
			h.BeforeRun(func(context.Context, *fmesh.FMesh) error { return fn() })
		})},
		{"BeforeCycle", hook(func(h *fmesh.Hooks, fn func() error) {
			h.BeforeCycle(func(context.Context, *fmesh.CycleContext) error { return fn() })
		})},
		{"AfterCycle", hook(func(h *fmesh.Hooks, fn func() error) {
			h.AfterCycle(func(context.Context, *fmesh.CycleContext) error { return fn() })
		})},
		{"AfterRun", hook(func(h *fmesh.Hooks, fn func() error) {
			h.AfterRun(func(context.Context, *fmesh.FMesh) error { return fn() })
		})},
		{"another goroutine", nil},
	}

	for _, sc := range structureChanges {
		for _, place := range places {
			t.Run(sc.name+" from "+place.name, func(t *testing.T) {
				var f *lockFixture
				var got error
				switch place.name {
				case "activation":
					f = newLockFixture(t, func(context.Context, *component.Component) error {
						got = sc.change(f)
						return nil
					})
					_, err := f.fm.Run(context.Background())
					require.NoError(t, err)
				case "another goroutine":
					done := make(chan error)
					f = newLockFixture(t, func(context.Context, *component.Component) error {
						go func() { done <- sc.change(f) }()
						got = <-done // the run is in progress until this returns
						return nil
					})
					_, err := f.fm.Run(context.Background())
					require.NoError(t, err)
				default:
					f = newLockFixture(t, nil)
					got = place.run(t, f, func() error { return sc.change(f) })
				}
				before := newLockFixture(t, nil).shape()

				require.ErrorIs(t, got, fmesh.ErrStructureLocked)
				assert.Equal(t, before, f.shape(), "a refused change must change nothing")
			})
		}
	}
}

func TestStructureLock_ChangesWorkOutsideRun(t *testing.T) {
	for _, sc := range structureChanges {
		t.Run(sc.name+" before Run", func(t *testing.T) {
			require.NoError(t, sc.change(newLockFixture(t, nil)))
		})
		t.Run(sc.name+" after Run", func(t *testing.T) {
			f := newLockFixture(t, nil)
			_, err := f.fm.Run(context.Background())
			require.NoError(t, err)
			require.NoError(t, sc.change(f))
		})
		t.Run(sc.name+" after a failed Run", func(t *testing.T) {
			f := newLockFixture(t, func(context.Context, *component.Component) error {
				return errors.New("boom")
			})
			_, err := f.fm.Run(context.Background())
			require.ErrorIs(t, err, fmesh.ErrHitAnErrorOrPanic)
			require.NoError(t, sc.change(f))
		})
		t.Run(sc.name+" after a panicking Run", func(t *testing.T) {
			f := newLockFixture(t, func(context.Context, *component.Component) error { panic("boom") })
			_, err := f.fm.Run(context.Background())
			require.ErrorIs(t, err, fmesh.ErrHitAnErrorOrPanic)
			require.NoError(t, sc.change(f))
		})
	}
}

func TestStructureLock_IsPerMesh(t *testing.T) {
	// An activation may build, change and run a mesh of its own: only the
	// outer mesh is locked.
	var innerErr error
	outer := newLockFixture(t, func(ctx context.Context, _ *component.Component) error {
		inner := newLockFixture(t, nil)
		if innerErr = inner.a.AddInputs("extra"); innerErr != nil {
			return innerErr
		}
		_, innerErr = inner.fm.Run(ctx)
		return innerErr
	})
	_, err := outer.fm.Run(context.Background())
	require.NoError(t, err)
	require.NoError(t, innerErr)
}

func TestStructureLock_ErrorNamesWhatWasRefused(t *testing.T) {
	var got error
	f := newLockFixture(t, nil)
	require.NoError(t, f.fm.SetupHooks(func(h *fmesh.Hooks) {
		h.BeforeRun(func(context.Context, *fmesh.FMesh) error {
			got = f.a.OutputByName("out").PipeTo(f.b.InputByName("in"))
			return nil
		})
	}))
	_, err := f.fm.Run(context.Background())
	require.NoError(t, err)
	require.EqualError(t, got, "mesh structure is locked while the mesh runs: cannot pipe a.out -> b.in")
}

func TestWithHooks_RegistersAtConstruction(t *testing.T) {
	var fired []string
	fm := mustMesh(t, "m", fmesh.WithHooks(func(h *fmesh.Hooks) {
		h.BeforeRun(func(context.Context, *fmesh.FMesh) error { fired = append(fired, "mesh"); return nil })
	}))
	in, err := port.NewInput("in", port.WithHooks(func(h *port.Hooks) {
		h.OnSignalsAdded(func(context.Context, *port.SignalsAddedContext) error {
			fired = append(fired, "port")
			return nil
		})
	}))
	require.NoError(t, err)
	c, err := component.New("c", component.WithActivationFunc(func(context.Context, *component.Component) error { return nil }))
	require.NoError(t, err)
	require.NoError(t, c.AttachInputPorts(in))
	require.NoError(t, fm.AddComponents(c))
	require.NoError(t, in.PutPayloads(1))

	_, err = fm.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"port", "mesh"}, fired)
}

func TestUnpipe_BetweenRuns(t *testing.T) {
	// Run, unpipe, run again: the second run behaves as if the pipe was never made.
	var bActivations int
	fm := mustMesh(t, "m")
	a := mustComponent(t, "a", func(_ context.Context, this *component.Component) error {
		return this.OutputByName("out").PutPayloads(1)
	})
	b := mustComponent(t, "b", func(context.Context, *component.Component) error { bActivations++; return nil })
	require.NoError(t, fm.AddComponents(a, b))
	require.NoError(t, a.OutputByName("out").PipeTo(b.InputByName("in")))

	require.NoError(t, a.InputByName("in").PutPayloads(1))
	_, err := fm.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, bActivations)

	require.NoError(t, a.OutputByName("out").Unpipe(b.InputByName("in")))
	require.NoError(t, a.InputByName("in").PutPayloads(1))
	ri, err := fm.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, bActivations, "b gets nothing once unpiped")
	assert.Equal(t, 2, ri.Cycles.Len(), "a, then the empty cycle that stops the run")
}

func TestRemovePorts_BetweenRuns(t *testing.T) {
	// Run, remove the piped input, run again: the mesh is valid and b gets nothing.
	var bActivations int
	fm := mustMesh(t, "m")
	a := mustComponent(t, "a", func(_ context.Context, this *component.Component) error {
		return this.OutputByName("out").PutPayloads(1)
	})
	b := mustComponent(t, "b", func(context.Context, *component.Component) error { bActivations++; return nil })
	require.NoError(t, fm.AddComponents(a, b))
	require.NoError(t, a.OutputByName("out").PipeTo(b.InputByName("in")))
	require.NoError(t, a.InputByName("in").PutPayloads(1))
	_, err := fm.Run(context.Background())
	require.NoError(t, err)

	require.NoError(t, b.RemoveInputs("in"))
	require.NoError(t, b.AddInputs("in"))
	require.NoError(t, a.InputByName("in").PutPayloads(1))
	_, err = fm.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, bActivations, "the new port has no pipe")
}
