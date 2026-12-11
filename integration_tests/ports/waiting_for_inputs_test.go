package ports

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

func Test_WaitingForInputs(t *testing.T) {
	tests := []struct {
		name       string
		setupFM    func() *fmesh.FMesh
		setInputs  func(fm *fmesh.FMesh)
		assertions func(t *testing.T, fm *fmesh.FMesh, cycles []*cycle.Cycle, err error)
	}{
		{
			name: "waiting for longer chain",
			setupFM: func() *fmesh.FMesh {
				getDoubler := func(name string) *component.Component {
					return testutil.MustComponent(name,
						component.WithInputs("i1"),
						component.WithOutputs("o1"),
						component.WithDescription("This component just doubles the input"),
						component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
							inputNum := this.InputByName("i1").Signals().FirstPayloadOrDefault(0)
							return this.OutputByName("o1").PutSignals(signal.New(inputNum * 2))
						}),
					)
				}

				d1 := getDoubler("d1")
				d2 := getDoubler("d2")
				d3 := getDoubler("d3")
				d4 := getDoubler("d4")
				d5 := getDoubler("d5")

				s := testutil.MustComponent("sum",
					component.WithInputs("i1", "i2"),
					component.WithOutputs("o1"),
					component.WithDescription("This component just sums 2 inputs"),
					component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
						if !this.Inputs().ByNames("i1", "i2").AllHaveSignals() {
							return component.ErrWaitKeepingInputs
						}

						inputNum1 := this.InputByName("i1").Signals().FirstPayloadOrDefault(0)
						inputNum2 := this.InputByName("i2").Signals().FirstPayloadOrDefault(0)

						return this.OutputByName("o1").PutSignals(signal.New(inputNum1 + inputNum2))
					}),
				)

				// This chain consists of 3 components: d1->d2->d3
				if err := d1.OutputByName("o1").PipeTo(d2.InputByName("i1")); err != nil {
					panic(err)
				}
				if err := d2.OutputByName("o1").PipeTo(d3.InputByName("i1")); err != nil {
					panic(err)
				}

				// This chain has only 2: d4->d5
				if err := d4.OutputByName("o1").PipeTo(d5.InputByName("i1")); err != nil {
					panic(err)
				}

				// Both chains go into summator
				if err := d3.OutputByName("o1").PipeTo(s.InputByName("i1")); err != nil {
					panic(err)
				}
				if err := d5.OutputByName("o1").PipeTo(s.InputByName("i2")); err != nil {
					panic(err)
				}

				fm := testutil.MustFMesh("fm", fmesh.WithErrorHandlingStrategy(fmesh.StopOnFirstErrorOrPanic), fmesh.WithCyclesLimit(5))
				if err := fm.AddComponents(d1, d2, d3, d4, d5, s); err != nil {
					panic(err)
				}
				return fm
			},
			setInputs: func(fm *fmesh.FMesh) {
				// Put 1 signal to each chain so they start in the same cycle
				if err := fm.Components().ByName("d1").InputByName("i1").PutSignals(signal.New(1)); err != nil {
					panic(err)
				}
				if err := fm.Components().ByName("d4").InputByName("i1").PutSignals(signal.New(2)); err != nil {
					panic(err)
				}
			},
			assertions: func(t *testing.T, fm *fmesh.FMesh, cycles []*cycle.Cycle, err error) {
				require.NoError(t, err)
				result, err := fm.Components().ByName("sum").OutputByName("o1").Signals().FirstPayload()
				require.NoError(t, err)
				assert.Equal(t, 16, result.(int))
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

func Test_WaitingForInputs_FlushesOutputs(t *testing.T) {
	// A waiting activation still ran: what it wrote before the wait goes out in
	// that cycle's drain, in both modes. "delay" feeds b one cycle late, so join
	// waits once (cycle 1) and succeeds in cycle 2.
	for _, tt := range []struct {
		name    string
		waitErr error
	}{
		{"keeping inputs", component.ErrWaitKeepingInputs},
		{"dropping inputs", component.ErrWaitDroppingInputs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			join := testutil.MustComponent("join",
				component.WithInputs("a", "b"),
				component.WithOutputs("out"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					if err := this.OutputByName("out").PutPayloads("progress"); err != nil {
						return err
					}
					if !this.InputByName("b").HasSignals() {
						return tt.waitErr
					}
					return this.OutputByName("out").PutPayloads("result")
				}))
			delay := testutil.MustComponent("delay",
				component.WithInputs("in"),
				component.WithOutputs("out"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					return this.OutputByName("out").PutPayloads(1)
				}))
			var got [][]any
			sink := testutil.MustComponent("sink",
				component.WithInputs("in"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					got = append(got, slices.Collect(this.InputByName("in").Signals().Payloads()))
					return nil
				}))
			require.NoError(t, delay.OutputByName("out").PipeTo(join.InputByName("b")))
			require.NoError(t, join.OutputByName("out").PipeTo(sink.InputByName("in")))

			fm, err := fmesh.New("m")
			require.NoError(t, err)
			require.NoError(t, fm.AddComponents(join, delay, sink))
			require.NoError(t, join.InputByName("a").PutPayloads(1))
			require.NoError(t, delay.InputByName("in").PutPayloads(1))

			ri, err := fm.Run(context.Background())
			require.NoError(t, err)

			first := ri.Cycles.First().ActivationResults().ByName("join")
			require.NotNil(t, first)
			assert.True(t, first.IsWaiting(), "join waits in the first cycle")
			assert.Equal(t, [][]any{{"progress"}, {"progress", "result"}}, got,
				"each activation's output goes out once, in the cycle after it")
		})
	}
}
