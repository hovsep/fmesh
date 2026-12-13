package computation

import (
	"context"
	"slices"
	"testing"

	"github.com/hovsep/fmesh/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/cycle"
	"github.com/hovsep/fmesh/signal"
)

func Test_Math(t *testing.T) {
	tests := []struct {
		name       string
		setupFM    func() *fmesh.FMesh
		setInputs  func(fm *fmesh.FMesh)
		assertions func(t *testing.T, fm *fmesh.FMesh, cycles []*cycle.Cycle, err error)
	}{
		{
			name: "add and multiply",
			setupFM: func() *fmesh.FMesh {
				c1 := testutil.MustComponent("c1",
					component.WithInputs("num"),
					component.WithOutputs("res"),
					component.WithDescription("adds 2 to the input"),
					component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
						num := this.InputByName("num").Signals().FirstPayloadOrNil()
						return this.OutputByName("res").PutSignals(signal.New(num.(int) + 2))
					}),
				)

				c2 := testutil.MustComponent("c2",
					component.WithInputs("num"),
					component.WithOutputs("res"),
					component.WithDescription("multiplies by 3"),
					component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
						num := this.InputByName("num").Signals().FirstPayloadOrDefault(0)
						return this.OutputByName("res").PutSignals(signal.New(num * 3))
					}),
				)

				if err := c1.OutputByName("res").PipeTo(c2.InputByName("num")); err != nil {
					panic(err)
				}
				fm := testutil.MustFMesh("fm", fmesh.WithErrorHandlingStrategy(fmesh.StopOnFirstErrorOrPanic), fmesh.WithCyclesLimit(10))
				if err := fm.AddComponents(c1, c2); err != nil {
					panic(err)
				}
				return fm
			},
			setInputs: func(fm *fmesh.FMesh) {
				if err := fm.Components().ByName("c1").InputByName("num").PutSignals(signal.New(32)); err != nil {
					panic(err)
				}
			},
			assertions: func(t *testing.T, fm *fmesh.FMesh, cycles []*cycle.Cycle, err error) {
				require.NoError(t, err)
				assert.Len(t, cycles, 3)

				resultSignals := fm.Components().ByName("c2").OutputByName("res").Signals()
				sig, err := resultSignals.FirstPayload()
				require.NoError(t, err)
				assert.Equal(t, 1, resultSignals.Len())
				assert.Equal(t, 102, sig.(int))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm := tt.setupFM()
			tt.setInputs(fm)
			runResult, err := fm.Run(context.Background())
			cycles := slices.Collect(runResult.Cycles.All())
			tt.assertions(t, fm, cycles, err)
		})
	}
}
