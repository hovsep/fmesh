package fmesh

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/cycle"
	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_MultipleRun(t *testing.T) {
	t.Run("run result is initialized before each run", func(t *testing.T) {
		fm := mustNewFMesh("test fm")
		require.NoError(t, fm.AddComponents(
			mustNewComponent("bypass",
				component.WithInputs("in"),
				component.WithOutputs("out"),
				component.WithDescription("Bypasses all signals"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					return port.ForwardSignals(context.Background(), this.InputByName("in"), this.OutputByName("out"))
				})),
		))

		for i := range 5 {
			require.NoError(t, fm.ComponentByName("bypass").InputByName("in").PutSignals(signal.New(i)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)
			assert.NotNil(t, runResult)
			assert.Equal(t, 2, runResult.Cycles.Len())
			assert.Equal(t, 1, runResult.Cycles.Count(func(c *cycle.Cycle) bool {
				return c.HasActivatedComponents()
			}))
		}
	})

	t.Run("component state persists between runs", func(t *testing.T) {
		fm := mustNewFMesh("test fm")
		require.NoError(t, fm.AddComponents(
			mustNewComponent("counter",
				component.WithInputs("trigger"),
				component.WithOutputs("count"),
				component.WithDescription("Increments internal counter on each activation"),
				component.WithInitialState(func(state component.State) {
					state.Set("count", 0)
				}),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					count := this.State().Get("count").(int)
					count++
					this.State().Set("count", count)
					return this.OutputByName("count").PutSignals(signal.New(count))
				})),
		))

		require.NoError(t, fm.ComponentByName("counter").InputByName("trigger").PutSignals(signal.New("go")))
		runResult1, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, runResult1.Cycles.Len())
		assert.Equal(t, 1, fm.ComponentByName("counter").State().Get("count"))

		require.NoError(t, fm.ComponentByName("counter").InputByName("trigger").PutSignals(signal.New("go")))
		runResult2, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, runResult2.Cycles.Len())
		assert.Equal(t, 2, fm.ComponentByName("counter").State().Get("count"))

		require.NoError(t, fm.ComponentByName("counter").InputByName("trigger").PutSignals(signal.New("go")))
		runResult3, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, runResult3.Cycles.Len())
		assert.Equal(t, 3, fm.ComponentByName("counter").State().Get("count"))
	})

	t.Run("signals on output ports are cleared between runs", func(t *testing.T) {
		fm := mustNewFMesh("test fm")
		require.NoError(t, fm.AddComponents(
			mustNewComponent("producer",
				component.WithInputs("trigger"),
				component.WithOutputs("out"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					return this.OutputByName("out").PutSignals(signal.New("data"))
				})),
			mustNewComponent("consumer",
				component.WithInputs("in"),
				component.WithOutputs("piped_out", "unpiped_out"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					count := this.InputByName("in").Signals().Len()
					if err := this.OutputByName("piped_out").PutSignals(signal.New(count)); err != nil {
						return err
					}
					return this.OutputByName("unpiped_out").PutSignals(signal.New(count))
				})),
			mustNewComponent("final",
				component.WithInputs("in"),
				component.WithOutputs("result"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					count := this.InputByName("in").Signals().Len()
					return this.OutputByName("result").PutSignals(signal.New(count))
				})),
		))

		require.NoError(t, fm.ComponentByName("producer").OutputByName("out").
			PipeTo(fm.ComponentByName("consumer").InputByName("in")))
		require.NoError(t, fm.ComponentByName("consumer").OutputByName("piped_out").
			PipeTo(fm.ComponentByName("final").InputByName("in")))

		// Run 1
		require.NoError(t, fm.ComponentByName("producer").InputByName("trigger").PutSignals(signal.New("go")))
		runResult1, err := fm.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, runResult1)

		producerOutputSignals := fm.ComponentByName("producer").OutputByName("out").Signals().Len()
		t.Logf("Run 1: Producer output port has %d signals after run", producerOutputSignals)

		consumerUnpipedSignals1 := fm.ComponentByName("consumer").OutputByName("unpiped_out").Signals().Len()
		assert.Equal(t, 1, consumerUnpipedSignals1, "Run 1: Consumer unpiped output should have 1 signal")

		finalResultSignals1 := fm.ComponentByName("final").OutputByName("result").Signals().Len()
		assert.Equal(t, 1, finalResultSignals1, "Run 1: Final component should have 1 signal")

		// Run 2
		require.NoError(t, fm.ComponentByName("producer").InputByName("trigger").PutSignals(signal.New("go")))
		runResult2, err := fm.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, runResult2)

		// Check that final component received exactly 1 signal in Run 2 (not accumulated from Run 1)
		count := fm.ComponentByName("final").OutputByName("result").Signals().FirstPayloadOrDefault(0)
		assert.Equal(t, 1, count, "Final component should receive 1 signal per run, not accumulated signals from previous runs")

		producerOutputSignals2 := fm.ComponentByName("producer").OutputByName("out").Signals().Len()
		t.Logf("Run 2: Producer output port has %d signals after run", producerOutputSignals2)

		// Critical: Unpiped output should be cleared at start of Run 2, so it should only have 1 signal from this run
		consumerUnpipedSignals2 := fm.ComponentByName("consumer").OutputByName("unpiped_out").Signals().Len()
		assert.Equal(t, 1, consumerUnpipedSignals2, "Run 2: Consumer unpiped output should have 1 signal (not accumulated from Run 1)")

		finalResultSignals2 := fm.ComponentByName("final").OutputByName("result").Signals().Len()
		assert.Equal(t, 1, finalResultSignals2, "Run 2: Final component should have 1 signal (not accumulated from Run 1)")
	})

	t.Run("different cycle counts per run", func(t *testing.T) {
		fm := mustNewFMesh("test fm")
		require.NoError(t, fm.AddComponents(
			mustNewComponent("repeater",
				component.WithInputs("in"),
				component.WithOutputs("out"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					count := this.InputByName("in").Signals().FirstPayloadOrDefault(0)
					if count > 0 {
						return this.OutputByName("out").PutSignals(signal.New(count - 1))
					}
					return nil
				})),
		))

		require.NoError(t, fm.ComponentByName("repeater").OutputByName("out").
			PipeTo(fm.ComponentByName("repeater").InputByName("in")))

		require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(2)))
		runResult1, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 4, runResult1.Cycles.Len(), "Run 1: expected 4 cycles (3 with activation + 1 empty)")

		require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(4)))
		runResult2, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 6, runResult2.Cycles.Len(), "Run 2: expected 6 cycles (5 with activation + 1 empty)")

		require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(0)))
		runResult3, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, runResult3.Cycles.Len(), "Run 3: expected 2 cycles (1 with activation + 1 empty)")
	})

	t.Run("hooks execute correctly across multiple runs", func(t *testing.T) {
		beforeRunCount := 0
		afterRunCount := 0
		beforeCycleCount := 0
		afterCycleCount := 0

		fm := mustNewFMesh("test fm")
		require.NoError(t, fm.SetupHooks(func(h *Hooks) {
			h.BeforeRun(func(_ context.Context, fm *FMesh) error {
				beforeRunCount++
				return nil
			})
			h.AfterRun(func(_ context.Context, fm *FMesh) error {
				afterRunCount++
				return nil
			})
			h.BeforeCycle(func(_ context.Context, ctx *CycleContext) error {
				beforeCycleCount++
				return nil
			})
			h.AfterCycle(func(_ context.Context, ctx *CycleContext) error {
				afterCycleCount++
				return nil
			})
		}))
		require.NoError(t, fm.AddComponents(
			mustNewComponent("simple",
				component.WithInputs("in"),
				component.WithOutputs("out"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					return port.ForwardSignals(context.Background(), this.InputByName("in"), this.OutputByName("out"))
				})),
		))

		require.NoError(t, fm.ComponentByName("simple").InputByName("in").PutSignals(signal.New(1)))
		_, err := fm.Run(context.Background())
		require.NoError(t, err)

		require.NoError(t, fm.ComponentByName("simple").InputByName("in").PutSignals(signal.New(2)))
		_, err = fm.Run(context.Background())
		require.NoError(t, err)

		require.NoError(t, fm.ComponentByName("simple").InputByName("in").PutSignals(signal.New(3)))
		_, err = fm.Run(context.Background())
		require.NoError(t, err)

		assert.Equal(t, 3, beforeRunCount, "BeforeRun should be called 3 times")
		assert.Equal(t, 3, afterRunCount, "AfterRun should be called 3 times")
		assert.Equal(t, 6, beforeCycleCount, "BeforeCycle should be called 6 times (2 per run)")
		assert.Equal(t, 6, afterCycleCount, "AfterCycle should be called 6 times (2 per run)")
	})

	t.Run("mesh with error handling strategy stops on error", func(t *testing.T) {
		fm := mustNewFMesh("test fm", WithErrorHandlingStrategy(StopOnFirstErrorOrPanic), WithUnlimitedCycles())
		require.NoError(t, fm.AddComponents(
			mustNewComponent("faulty",
				component.WithInputs("trigger"),
				component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
					return errors.New("intentional error")
				})),
		))

		require.NoError(t, fm.ComponentByName("faulty").InputByName("trigger").PutSignals(signal.New("go")))
		runResult1, err := fm.Run(context.Background())
		require.Error(t, err, "Run 1 should fail")
		assert.True(t, runResult1.Cycles.Last().HasActivationErrors())
	})

	t.Run("runtime info duration is per run", func(t *testing.T) {
		// The bubble's fake clock makes the sleeps exact and instant: a run that
		// sleeps 10ms lasts exactly 10ms, with no tolerance needed under -race.
		synctest.Test(t, func(t *testing.T) {
			fm := mustNewFMesh("test fm")
			require.NoError(t, fm.AddComponents(
				mustNewComponent("sleeper",
					component.WithInputs("in"),
					component.WithOutputs("out"),
					component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
						time.Sleep(this.InputByName("in").Signals().FirstPayloadOrDefault(time.Duration(0)))
						return nil
					})),
			))

			require.NoError(t, fm.ComponentByName("sleeper").InputByName("in").PutSignals(signal.New(10*time.Millisecond)))
			runResult1, err := fm.Run(context.Background())
			require.NoError(t, err)
			assert.Equal(t, 10*time.Millisecond, runResult1.Duration())

			// Let the clock move between runs, so "started after" is decidable.
			synctest.Sleep(time.Millisecond)

			require.NoError(t, fm.ComponentByName("sleeper").InputByName("in").PutSignals(signal.New(50*time.Millisecond)))
			runResult2, err := fm.Run(context.Background())
			require.NoError(t, err)
			assert.Equal(t, 50*time.Millisecond, runResult2.Duration(),
				"run 2 measures only itself, not the time since run 1 started")

			assert.True(t, runResult2.StartedAt.After(runResult1.StoppedAt),
				"run 2 must start its own clock, not continue run 1's")
		})
	})

	t.Run("cycles history limit trims retained cycles to a sliding window", func(t *testing.T) {
		newRepeaterMesh := func(opts ...Option) *FMesh {
			fm := mustNewFMesh("test fm", opts...)
			require.NoError(t, fm.AddComponents(
				mustNewComponent("repeater",
					component.WithInputs("in"),
					component.WithOutputs("out"),
					component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
						count := this.InputByName("in").Signals().FirstPayloadOrDefault(0)
						if count > 0 {
							return this.OutputByName("out").PutSignals(signal.New(count - 1))
						}
						return nil
					})),
			))
			require.NoError(t, fm.ComponentByName("repeater").OutputByName("out").
				PipeTo(fm.ComponentByName("repeater").InputByName("in")))
			return fm
		}

		t.Run("limit smaller than run length", func(t *testing.T) {
			fm := newRepeaterMesh(WithCyclesHistoryLimit(3))

			// Observe retention during the run, not only in the returned result:
			// the retained history must never exceed the limit between cycles.
			var maxObservedLen int
			var observedCycles int
			require.NoError(t, fm.SetupHooks(func(h *Hooks) {
				h.AfterCycle(func(_ context.Context, ctx *CycleContext) error {
					observedCycles++
					if l := ctx.FMesh.runtimeInfo.Cycles.Len(); l > maxObservedLen {
						maxObservedLen = l
					}
					return nil
				})
			}))

			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(5)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)

			// 5 -> 4 -> 3 -> 2 -> 1 -> 0 (6 activated cycles) + 1 empty cycle = 7 total cycles (M = 7)
			const totalCycles = 7
			assert.Equal(t, 3, runResult.Cycles.Len())
			assert.Equal(t, totalCycles, runResult.Cycles.Last().Number())
			assert.Equal(t, totalCycles-3+1, runResult.Cycles.First().Number())

			// The mesh executed more cycles than it retained, and retention never exceeded the limit mid-run.
			assert.Equal(t, totalCycles, observedCycles)
			assert.LessOrEqual(t, maxObservedLen, 3)
		})

		t.Run("limit larger than run length retains full history", func(t *testing.T) {
			fm := newRepeaterMesh(WithCyclesHistoryLimit(100))
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(2)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)

			assert.Equal(t, 4, runResult.Cycles.Len())
			assert.Equal(t, 1, runResult.Cycles.First().Number())
			assert.Equal(t, 4, runResult.Cycles.Last().Number())
		})

		t.Run("window stays exact over many evictions", func(t *testing.T) {
			fm := newRepeaterMesh(WithCyclesHistoryLimit(5))
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(200)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)

			// 201 activated cycles + 1 empty one; the last 5 are kept, in order.
			require.Equal(t, 5, runResult.Cycles.Len())
			for i, c := range slices.Collect(runResult.Cycles.All()) {
				assert.Equal(t, 198+i, c.Number())
			}
		})

		t.Run("default limit bounds the history of a run with unlimited cycles", func(t *testing.T) {
			fm := newRepeaterMesh(WithUnlimitedCycles(), WithUnlimitedTime())
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(4999)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)

			// 5000 activated cycles + 1 empty one; numbering is unaffected by eviction.
			assert.Equal(t, 1000, runResult.Cycles.Len())
			assert.Equal(t, 5001, runResult.Cycles.Last().Number())
			assert.Equal(t, 4002, runResult.Cycles.First().Number())
		})

		t.Run("default limit keeps every cycle of a run on the default cycles limit", func(t *testing.T) {
			fm := newRepeaterMesh()
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(5000)))
			runResult, err := fm.Run(context.Background())
			require.ErrorIs(t, err, ErrReachedMaxAllowedCycles)

			assert.Equal(t, 1000, runResult.Cycles.Len())
			assert.Equal(t, 1, runResult.Cycles.First().Number())
			assert.Equal(t, 1000, runResult.Cycles.Last().Number())
		})

		t.Run("default limit bounds the history of a run with a cycles limit above it", func(t *testing.T) {
			fm := newRepeaterMesh(WithCyclesLimit(2000), WithUnlimitedTime())
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(5000)))
			runResult, err := fm.Run(context.Background())
			require.ErrorIs(t, err, ErrReachedMaxAllowedCycles)

			assert.Equal(t, 1000, runResult.Cycles.Len())
			assert.Equal(t, 1001, runResult.Cycles.First().Number())
			assert.Equal(t, 2000, runResult.Cycles.Last().Number())
		})

		t.Run("unlimited history keeps every cycle", func(t *testing.T) {
			fm := newRepeaterMesh(WithUnlimitedCycles(), WithUnlimitedTime(), WithUnlimitedCyclesHistory())
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(4999)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)

			assert.Equal(t, 5001, runResult.Cycles.Len())
			assert.Equal(t, 1, runResult.Cycles.First().Number())
			assert.Equal(t, 5001, runResult.Cycles.Last().Number())
		})
	})

	t.Run("the mesh lets go of a run's history once Run returns", func(t *testing.T) {
		fm := mustNewFMesh("test fm")
		require.NoError(t, fm.AddComponents(mustNewComponent("c",
			component.WithInputs("in"),
			component.WithActivationFunc(func(context.Context, *component.Component) error { return nil }))))
		require.NoError(t, fm.ComponentByName("c").InputByName("in").PutSignals(signal.New(1)))

		runResult, err := fm.Run(context.Background())
		require.NoError(t, err)

		assert.Equal(t, 2, runResult.Cycles.Len(), "the caller keeps the whole history")
		assert.NotSame(t, runResult, fm.runtimeInfo)
		assert.Zero(t, fm.runtimeInfo.Cycles.Len())
	})

	t.Run("a panicking AfterRun hook does not leak its run's history into the next run", func(t *testing.T) {
		fm := mustNewFMesh("test fm")
		require.NoError(t, fm.AddComponents(mustNewComponent("c",
			component.WithInputs("in"),
			component.WithActivationFunc(func(context.Context, *component.Component) error { return nil }))))
		seed := func() {
			require.NoError(t, fm.ComponentByName("c").InputByName("in").PutSignals(signal.New(1)))
		}

		var panickedRun *RuntimeInfo
		require.NoError(t, fm.SetupHooks(func(h *Hooks) {
			h.AfterRun(func(_ context.Context, mesh *FMesh) error {
				if panickedRun == nil {
					panickedRun = mesh.runtimeInfo
					panic("after run exploded")
				}
				return nil
			})
		}))

		seed()
		require.PanicsWithValue(t, "after run exploded", func() {
			_, _ = fm.Run(context.Background())
		})
		require.NotNil(t, panickedRun)
		assert.NotSame(t, panickedRun, fm.runtimeInfo, "the mesh lets go of the panicked run's history")
		assert.Zero(t, fm.runtimeInfo.Cycles.Len())

		seed()
		ri, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, ri.Cycles.Len())
		assert.Equal(t, 2, ri.Cycles.Last().Number(), "cycle numbering restarts with the run")
		assert.Equal(t, 2, panickedRun.Cycles.Len(), "the next run does not append to the panicked run's history")
	})

	t.Run("NoInput activation results are never recorded", func(t *testing.T) {
		newMeshWithIdleComponent := func(opts ...Option) *FMesh {
			fm := mustNewFMesh("test fm", opts...)
			require.NoError(t, fm.AddComponents(
				mustNewComponent("repeater",
					component.WithInputs("in"),
					component.WithOutputs("out"),
					component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
						count := this.InputByName("in").Signals().FirstPayloadOrDefault(0)
						if count > 0 {
							return this.OutputByName("out").PutSignals(signal.New(count - 1))
						}
						return nil
					})),
				// idle never receives any input, so it always reports ActivationCodeNoInput
				mustNewComponent("idle",
					component.WithInputs("in"),
					component.WithOutputs("out"),
					component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
						return nil
					})),
			))
			require.NoError(t, fm.ComponentByName("repeater").OutputByName("out").
				PipeTo(fm.ComponentByName("repeater").InputByName("in")))
			return fm
		}

		t.Run("idle component's results never appear, mesh still drains and stops correctly", func(t *testing.T) {
			fm := newMeshWithIdleComponent()
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(2)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)

			// 2 -> 1 -> 0 (3 activated cycles) + 1 empty cycle = 4 total cycles
			assert.Equal(t, 4, runResult.Cycles.Len())

			for c := range runResult.Cycles.All() {
				assert.Nil(t, c.ActivationResults().ByName("idle"), "cycle #%d", c.Number())

				repeaterResult := c.ActivationResults().ByName("repeater")
				if repeaterResult == nil {
					// repeater itself had no input in the final cycle: its NoInput result is not recorded either.
					continue
				}
				assert.True(t, repeaterResult.Activated())
				assert.NotEqual(t, component.ActivationCodeNoInput, repeaterResult.Code())
			}
		})

		t.Run("combined with a cycles history limit", func(t *testing.T) {
			fm := newMeshWithIdleComponent(WithCyclesHistoryLimit(2))
			require.NoError(t, fm.ComponentByName("repeater").InputByName("in").PutSignals(signal.New(5)))
			runResult, err := fm.Run(context.Background())
			require.NoError(t, err)

			assert.Equal(t, 2, runResult.Cycles.Len())
			for c := range runResult.Cycles.All() {
				assert.Nil(t, c.ActivationResults().ByName("idle"), "cycle #%d", c.Number())
			}
		})
	})
}

func Test_Concurrency(t *testing.T) {
	// buildMesh returns a mesh of n components that each sleep while counting how
	// many activations are in flight, and the peak it saw.
	buildMesh := func(t *testing.T, n int, opts ...Option) (*FMesh, func() int) {
		t.Helper()
		var mu sync.Mutex
		inFlight, peak := 0, 0
		fm := mustNewFMesh("fm", opts...)
		for i := range n {
			require.NoError(t, fm.AddComponents(mustNewComponent(fmt.Sprintf("c%d", i),
				component.WithInputs("in"),
				component.WithActivationFunc(func(context.Context, *component.Component) error {
					mu.Lock()
					inFlight++
					peak = max(peak, inFlight)
					mu.Unlock()
					time.Sleep(time.Millisecond)
					mu.Lock()
					inFlight--
					mu.Unlock()
					return nil
				}))))
			require.NoError(t, fm.ComponentByName(fmt.Sprintf("c%d", i)).InputByName("in").PutSignals(signal.New(i)))
		}
		return fm, func() int {
			mu.Lock()
			defer mu.Unlock()
			return peak
		}
	}

	t.Run("at most MaxConcurrency activations run at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fm, peak := buildMesh(t, 10, WithMaxConcurrency(3))
			ri, err := fm.Run(context.Background())
			require.NoError(t, err)
			assert.Equal(t, 10, ri.Cycles.First().ActivationResults().Len())
			assert.Equal(t, 3, peak())
		})
	})

	t.Run("unlimited runs every ready component at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fm, peak := buildMesh(t, 10, WithUnlimitedConcurrency())
			_, err := fm.Run(context.Background())
			require.NoError(t, err)
			assert.Equal(t, 10, peak())
		})
	})

	// Components that wait for each other within a cycle are not allowed, but they
	// are the one case where the two models differ in outcome, so pin it.
	t.Run("unlimited lets activations of one cycle meet", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			const n = 8
			var arrived sync.WaitGroup
			arrived.Add(n)
			fm := mustNewFMesh("fm", WithUnlimitedConcurrency())
			for i := range n {
				require.NoError(t, fm.AddComponents(mustNewComponent(fmt.Sprintf("c%d", i),
					component.WithInputs("in"),
					component.WithActivationFunc(func(context.Context, *component.Component) error {
						arrived.Done()
						arrived.Wait()
						return nil
					}))))
				require.NoError(t, fm.ComponentByName(fmt.Sprintf("c%d", i)).InputByName("in").PutSignals(signal.New(i)))
			}
			_, err := fm.Run(context.Background())
			require.NoError(t, err)
		})
	})
}

func Test_RunGuard(t *testing.T) {
	// guardMesh builds a mesh with one component "c" that runs activate, and
	// returns a seed func that puts one signal on its input.
	guardMesh := func(t *testing.T, activate component.ActivationFunc) (fm *FMesh, seed func()) {
		t.Helper()
		fm = mustNewFMesh("guarded")
		c := mustNewComponent("c", component.WithInputs("in"), component.WithOutputs("out"),
			component.WithActivationFunc(activate))
		require.NoError(t, fm.AddComponents(c))
		return fm, func() { mustPutSignals(c.InputByName("in"), signal.New(1)) }
	}
	noop := func(context.Context, *component.Component) error { return nil }

	t.Run("concurrent run is rejected and the first run is untouched", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		fm, seed := guardMesh(t, func(context.Context, *component.Component) error {
			close(started)
			<-release
			return nil
		})
		seed()

		var (
			firstRI  *RuntimeInfo
			firstErr error
			wg       sync.WaitGroup
		)
		wg.Go(func() { firstRI, firstErr = fm.Run(context.Background()) })
		<-started

		ri, err := fm.Run(context.Background())
		close(release)
		wg.Wait()

		require.ErrorIs(t, err, ErrAlreadyRunning)
		assert.Nil(t, ri)
		require.NoError(t, firstErr)
		require.NotNil(t, firstRI)
		assert.Equal(t, 2, firstRI.Cycles.Len())
	})

	t.Run("reentrant run from a hook is rejected", func(t *testing.T) {
		fm, seed := guardMesh(t, noop)
		seed()

		var innerRI *RuntimeInfo
		var innerErr error
		require.NoError(t, fm.SetupHooks(func(h *Hooks) {
			h.BeforeCycle(func(ctx context.Context, cc *CycleContext) error {
				if cc.Cycle.Number() == 1 {
					innerRI, innerErr = cc.FMesh.Run(ctx)
				}
				return nil
			})
		}))

		ri, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, ri.Cycles.Len())
		require.ErrorIs(t, innerErr, ErrAlreadyRunning)
		assert.Nil(t, innerRI)
	})

	t.Run("reentrant run from an activation function is rejected", func(t *testing.T) {
		var fm *FMesh
		var innerErr error
		fm, seed := guardMesh(t, func(ctx context.Context, _ *component.Component) error {
			_, innerErr = fm.Run(ctx)
			return nil
		})
		seed()

		_, err := fm.Run(context.Background())
		require.NoError(t, err)
		require.ErrorIs(t, innerErr, ErrAlreadyRunning)
	})

	t.Run("guard is released after a run fails", func(t *testing.T) {
		fm, seed := guardMesh(t, noop)
		failOnce := errors.New("before run failed")
		failed := false
		require.NoError(t, fm.SetupHooks(func(h *Hooks) {
			h.BeforeRun(func(context.Context, *FMesh) error {
				if !failed {
					failed = true
					return failOnce
				}
				return nil
			})
		}))
		seed()

		_, err := fm.Run(context.Background())
		require.ErrorIs(t, err, failOnce)

		ri, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, ri.Cycles.Len())
	})

	t.Run("guard is released after clearing outputs fails", func(t *testing.T) {
		fm, seed := guardMesh(t, noop)
		out := fm.ComponentByName("c").OutputByName("out")
		failClear := errors.New("clear failed")
		failed := false
		require.NoError(t, out.SetupHooks(func(h *port.Hooks) {
			h.OnClear(func(context.Context, *port.ClearContext) error {
				if !failed {
					failed = true
					return failClear
				}
				return nil
			})
		}))
		mustPutSignals(out, signal.New("left over"))
		seed()

		_, err := fm.Run(context.Background())
		require.ErrorIs(t, err, failClear)

		ri, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, ri.Cycles.Len())
	})

	t.Run("guard is released after an AfterRun hook panics", func(t *testing.T) {
		fm, seed := guardMesh(t, noop)
		panicked := false
		require.NoError(t, fm.SetupHooks(func(h *Hooks) {
			h.AfterRun(func(context.Context, *FMesh) error {
				if !panicked {
					panicked = true
					panic("after run exploded")
				}
				return nil
			})
		}))
		seed()

		require.PanicsWithValue(t, "after run exploded", func() {
			_, _ = fm.Run(context.Background())
		})

		seed()
		ri, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.NotNil(t, ri)
	})
}
