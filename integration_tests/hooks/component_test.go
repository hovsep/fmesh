package hooks

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/internal/testutil"
	"github.com/hovsep/fmesh/signal"
)

// Component hooks: which ones fire, in what order, and what the activation
// context carries.

// recorder collects hook names in firing order.
type recorder struct {
	events []string
}

func (r *recorder) add(event string) { r.events = append(r.events, event) }

// componentWith builds a single-component mesh whose activation runs af.
func componentWith(t *testing.T, af component.ActivationFunc, hooks func(*component.Hooks)) *component.Component {
	t.Helper()
	c := testutil.MustComponent("processor",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(af))
	if hooks != nil {
		require.NoError(t, c.SetupHooks(hooks))
	}
	return c
}

func TestComponentHooks_FiringOrderOnSuccess(t *testing.T) {
	var log recorder

	c := componentWith(t,
		func(_ context.Context, this *component.Component) error {
			log.add("activation")
			return this.OutputByName("out").PutSignals(signal.New(1))
		},
		func(h *component.Hooks) {
			h.BeforeActivation(func(context.Context, *component.Component) error {
				log.add("before")
				return nil
			})
			h.AfterActivation(func(context.Context, *component.ActivationContext) error {
				log.add("after")
				return nil
			})
		})

	require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))
	require.True(t, c.MaybeActivate(context.Background()).Activated())

	assert.Equal(t, []string{"before", "activation", "after"}, log.events)
}

func TestComponentHooks_AfterActivationSeesEveryOutcome(t *testing.T) {
	// AfterActivation is the one outcome hook: it fires once whatever happened,
	// and the result code tells the outcomes apart.
	tests := []struct {
		name     string
		activate component.ActivationFunc
		wantCode component.ActivationResultCode
	}{
		{
			name:     "success",
			activate: func(context.Context, *component.Component) error { return nil },
			wantCode: component.ActivationCodeOK,
		},
		{
			name:     "error",
			activate: func(context.Context, *component.Component) error { return errors.New("boom") },
			wantCode: component.ActivationCodeFailed,
		},
		{
			name:     "panic",
			activate: func(context.Context, *component.Component) error { panic("boom") },
			wantCode: component.ActivationCodePanicked,
		},
		{
			name:     "waiting, dropping inputs",
			activate: func(context.Context, *component.Component) error { return component.ErrWaitDroppingInputs },
			wantCode: component.ActivationCodeWaitingForInputsClear,
		},
		{
			name:     "waiting, keeping inputs",
			activate: func(context.Context, *component.Component) error { return component.ErrWaitKeepingInputs },
			wantCode: component.ActivationCodeWaitingForInputsKeep,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var seen []component.ActivationResultCode
			c := componentWith(t, tt.activate, func(h *component.Hooks) {
				h.AfterActivation(func(_ context.Context, ac *component.ActivationContext) error {
					seen = append(seen, ac.Result.Code())
					return nil
				})
			})

			require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))
			result := c.MaybeActivate(context.Background())

			assert.Equal(t, tt.wantCode, result.Code())
			assert.Equal(t, []component.ActivationResultCode{tt.wantCode}, seen)
		})
	}
}

func TestComponentHooks_ActivationContextCarriesComponentAndResult(t *testing.T) {
	var gotName string
	var gotCode component.ActivationResultCode
	var gotOutputs int

	c := componentWith(t,
		func(_ context.Context, this *component.Component) error {
			return this.OutputByName("out").PutSignals(signal.New(100))
		},
		func(h *component.Hooks) {
			h.AfterActivation(func(_ context.Context, activation *component.ActivationContext) error {
				gotName = activation.Component.Name()
				gotCode = activation.Result.Code()
				// Outputs are still on the port here — the drain happens later.
				gotOutputs = activation.Component.OutputByName("out").Signals().Len()
				return nil
			})
		})

	require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))
	c.MaybeActivate(context.Background())

	assert.Equal(t, "processor", gotName)
	assert.Equal(t, component.ActivationCodeOK, gotCode)
	assert.Equal(t, 1, gotOutputs)
}

func TestComponentHooks_NoActivationMeansNoHooks(t *testing.T) {
	var log recorder

	c := componentWith(t,
		func(context.Context, *component.Component) error { return nil },
		func(h *component.Hooks) {
			h.BeforeActivation(func(context.Context, *component.Component) error {
				log.add("before")
				return nil
			})
			h.AfterActivation(func(context.Context, *component.ActivationContext) error {
				log.add("after")
				return nil
			})
		})

	// No input: the component never activates, so nothing fires.
	result := c.MaybeActivate(context.Background())

	require.Equal(t, component.ActivationCodeNoInput, result.Code())
	assert.Empty(t, log.events)
}

func TestComponentHooks_AccumulateInRegistrationOrder(t *testing.T) {
	var log recorder

	// Hooks of the same type, and repeated SetupHooks calls, both accumulate.
	c := componentWith(t, func(context.Context, *component.Component) error { return nil },
		func(h *component.Hooks) {
			h.BeforeActivation(func(context.Context, *component.Component) error {
				log.add("first")
				return nil
			})
			h.BeforeActivation(func(context.Context, *component.Component) error {
				log.add("second")
				return nil
			})
		})
	require.NoError(t, c.SetupHooks(func(h *component.Hooks) {
		h.BeforeActivation(func(context.Context, *component.Component) error {
			log.add("third")
			return nil
		})
	}))

	require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))
	c.MaybeActivate(context.Background())

	assert.Equal(t, []string{"first", "second", "third"}, log.events)
}

func TestComponentHooks_EveryAfterActivationRunsWhenOneFails(t *testing.T) {
	var log recorder
	c := componentWith(t, func(context.Context, *component.Component) error { return nil },
		func(h *component.Hooks) {
			h.AfterActivation(func(context.Context, *component.ActivationContext) error {
				log.add("first")
				return errors.New("first failed")
			})
			h.AfterActivation(func(context.Context, *component.ActivationContext) error {
				log.add("second")
				return nil
			})
		})

	require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))
	ar := c.MaybeActivate(context.Background())

	assert.Equal(t, []string{"first", "second"}, log.events)
	assert.Equal(t, component.ActivationCodeFailed, ar.Code())
}

func TestComponentHooks_FireForEveryComponentInAMeshRun(t *testing.T) {
	var log recorder

	track := func(c *component.Component) *component.Component {
		require.NoError(t, c.SetupHooks(func(h *component.Hooks) {
			h.BeforeActivation(func(_ context.Context, this *component.Component) error {
				log.add(this.Name() + ":before")
				return nil
			})
			h.AfterActivation(func(_ context.Context, activation *component.ActivationContext) error {
				log.add(activation.Component.Name() + ":after")
				return nil
			})
		}))
		return c
	}

	producer := track(testutil.MustComponent("producer",
		component.WithInputs("in"), component.WithOutputs("out"),
		component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
			return this.OutputByName("out").PutSignals(signal.New(1))
		})))
	consumer := track(testutil.MustComponent("consumer",
		component.WithInputs("in"),
		component.WithActivationFunc(func(context.Context, *component.Component) error { return nil })))

	fm := testutil.MustFMesh("hooked")
	require.NoError(t, fm.AddComponents(producer, consumer))
	require.NoError(t, producer.OutputByName("out").PipeTo(consumer.InputByName("in")))
	require.NoError(t, producer.InputByName("in").PutSignals(signal.New(1)))

	_, err := fm.Run(context.Background())
	require.NoError(t, err)

	// The producer activates in cycle 1, the consumer in cycle 2 once the signal
	// has been drained to it.
	assert.Equal(t, []string{
		"producer:before", "producer:after",
		"consumer:before", "consumer:after",
	}, log.events)
}

func TestComponentHooks_HookFailureStopsTheMesh(t *testing.T) {
	c := componentWith(t,
		func(context.Context, *component.Component) error { return nil },
		func(h *component.Hooks) {
			h.BeforeActivation(func(context.Context, *component.Component) error {
				return errors.New("hook says no")
			})
		})

	fm := testutil.MustFMesh("failing-hook")
	require.NoError(t, fm.AddComponents(c))
	require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))

	_, err := fm.Run(context.Background())

	// A hook failure is an activation error, so the default strategy stops the run.
	require.ErrorIs(t, err, fmesh.ErrHitAnErrorOrPanic)
	assert.Contains(t, err.Error(), "hook says no")
}

func TestComponentHooks_FailureUnderEachStrategy(t *testing.T) {
	// A hook error is an activation error and a hook panic is a panic, so each
	// strategy treats them like the function's own; the run error still says
	// which hook failed.
	tests := []struct {
		name     string
		strategy fmesh.ErrorHandlingStrategy
		panics   bool
		wantErr  error
	}{
		{"error stops StopOnFirstErrorOrPanic", fmesh.StopOnFirstErrorOrPanic, false, fmesh.ErrHitAnErrorOrPanic},
		{"panic stops StopOnFirstErrorOrPanic", fmesh.StopOnFirstErrorOrPanic, true, fmesh.ErrHitAnErrorOrPanic},
		{"error passes StopOnFirstPanic", fmesh.StopOnFirstPanic, false, nil},
		{"panic stops StopOnFirstPanic", fmesh.StopOnFirstPanic, true, fmesh.ErrHitAPanic},
		{"error passes IgnoreAll", fmesh.IgnoreAll, false, nil},
		{"panic passes IgnoreAll", fmesh.IgnoreAll, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := componentWith(t, func(context.Context, *component.Component) error { return nil },
				func(h *component.Hooks) {
					h.AfterActivation(func(context.Context, *component.ActivationContext) error {
						if tt.panics {
							panic("hook panic")
						}
						return errors.New("hook error")
					})
				})
			fm := testutil.MustFMesh("hooked", fmesh.WithErrorHandlingStrategy(tt.strategy))
			require.NoError(t, fm.AddComponents(c))
			require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))

			ri, err := fm.Run(context.Background())

			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
				hookErr, ok := errors.AsType[*component.HookError](err)
				require.True(t, ok, "the run error reaches the *HookError")
				assert.Equal(t, "afterActivation", hookErr.Hook)
			}
			ar := ri.Cycles.First().ActivationResults().ByName("processor")
			require.NotNil(t, ar)
			wantCode := component.ActivationCodeFailed
			if tt.panics {
				wantCode = component.ActivationCodePanicked
			}
			assert.Equal(t, wantCode, ar.Code())
		})
	}
}

func TestComponentHooks_FailedAfterActivationEndsAWait(t *testing.T) {
	// A wait that keeps inputs, followed by a failing AfterActivation hook, is a
	// failed activation: the drain clears the inputs instead of holding them.
	activations := 0
	c := componentWith(t, func(context.Context, *component.Component) error {
		activations++
		return component.ErrWaitKeepingInputs
	}, func(h *component.Hooks) {
		h.AfterActivation(func(context.Context, *component.ActivationContext) error {
			return errors.New("hook error")
		})
	})
	fm := testutil.MustFMesh("waiting", fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll))
	require.NoError(t, fm.AddComponents(c))
	require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))

	_, err := fm.Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 1, activations, "inputs cleared, so nothing activates it again")
	assert.False(t, c.InputByName("in").HasSignals())
}
