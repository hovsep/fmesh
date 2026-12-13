package fmesh

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newInboxMesh builds double -> sink. sink records every payload it reads, one
// slice per activation.
func newInboxMesh(t *testing.T, inbox <-chan Inbound, opts ...Option) (mesh *FMesh, payloads *[][]any) {
	t.Helper()
	var got [][]any
	double := mustNewComponent("double",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
			for s := range this.InputByName("in").Signals().All() {
				if err := this.OutputByName("out").PutPayloads(s.Payload().(int) * 2); err != nil {
					return err
				}
			}
			return nil
		}))
	sink := mustNewComponent("sink",
		component.WithInputs("in"),
		component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
			got = append(got, slices.Collect(this.InputByName("in").Signals().Payloads()))
			return nil
		}))
	require.NoError(t, double.OutputByName("out").PipeTo(sink.InputByName("in")))

	opts = append([]Option{WithInbox(inbox), WithUnlimitedTime()}, opts...)
	fm := mustNewFMesh("inbox", opts...)
	require.NoError(t, fm.AddComponents(double, sink))
	return fm, &got
}

func doubleMsg(payloads ...any) Inbound {
	return Inbound{Component: "double", Port: "in", Signals: signal.NewGroup(payloads...)}
}

func TestWithInbox_Nil(t *testing.T) {
	_, err := New("m", WithInbox(nil))
	require.Error(t, err)
}

func TestInbox_BufferedMessagesLandAtOneBoundary(t *testing.T) {
	inbox := make(chan Inbound, 3)
	inbox <- doubleMsg(1)
	inbox <- doubleMsg(2, 3)
	inbox <- doubleMsg(4)
	close(inbox)

	fm, got := newInboxMesh(t, inbox)
	ri, err := fm.Run(context.Background())
	require.NoError(t, err)

	// All three before cycle 1, in channel order: one activation each.
	assert.Equal(t, [][]any{{2, 4, 6, 8}}, *got)
	assert.Equal(t, 3, ri.Cycles.Len(), "double, sink, then the empty cycle that stops the mesh")
}

func TestInbox_ClosedEmptyInboxIsTheNaturalStop(t *testing.T) {
	inbox := make(chan Inbound)
	close(inbox)

	fm, got := newInboxMesh(t, inbox)
	require.NoError(t, fm.ComponentByName("double").InputByName("in").PutPayloads(5))
	ri, err := fm.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, [][]any{{10}}, *got)
	assert.Equal(t, 3, ri.Cycles.Len())
}

func TestInbox_WaitsWhenIdle(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		t.Run(map[bool]string{false: "unbuffered", true: "buffered"}[buffered], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var inbox chan Inbound
				if buffered {
					inbox = make(chan Inbound, 8)
				} else {
					inbox = make(chan Inbound)
				}
				fm, got := newInboxMesh(t, inbox)

				done := make(chan error)
				go func() {
					_, err := fm.Run(context.Background())
					done <- err
				}()

				for i := 1; i <= 3; i++ {
					synctest.Wait() // Run is blocked on the inbox
					select {
					case err := <-done:
						t.Fatalf("Run returned while the inbox was open: %v", err)
					default:
					}
					inbox <- doubleMsg(i)
					synctest.Wait()
					assert.Len(t, *got, i, "message %d processed before the next one is sent", i)
				}

				close(inbox)
				require.NoError(t, <-done)
				assert.Equal(t, [][]any{{2}, {4}, {6}}, *got)
			})
		})
	}
}

func TestInbox_WaitingCyclesAreRecorded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inbox := make(chan Inbound)
		fm, _ := newInboxMesh(t, inbox)

		var ri *RuntimeInfo
		done := make(chan error)
		go func() {
			var err error
			ri, err = fm.Run(context.Background())
			done <- err
		}()

		synctest.Wait() // Run is waiting on the inbox
		inbox <- doubleMsg(1)
		synctest.Wait()
		close(inbox)
		require.NoError(t, <-done)

		// Cycle 1: nothing seeded, empty, the mesh waits. Cycles 2-3 process the
		// message, cycle 4 is empty again and the closed inbox stops the mesh.
		require.Equal(t, 4, ri.Cycles.Len())
		active := make([]bool, 0, 4)
		for c := range ri.Cycles.All() {
			active = append(active, c.HasActivatedComponents())
		}
		assert.Equal(t, []bool{false, true, true, false}, active)
	})
}

func TestInbox_ContextEndsTheWait(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fm, _ := newInboxMesh(t, make(chan Inbound))
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error)
			go func() {
				_, err := fm.Run(ctx)
				done <- err
			}()
			synctest.Wait()
			cancel()
			err := <-done
			require.ErrorIs(t, err, ErrRunCanceled)
			require.ErrorIs(t, err, context.Canceled)
		})
	})

	t.Run("time limit", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fm, _ := newInboxMesh(t, make(chan Inbound), WithTimeLimit(time.Second))
			_, err := fm.Run(context.Background())
			require.ErrorIs(t, err, ErrTimeLimitExceeded)
		})
	})
}

func TestInbox_CycleLimitStopsInsteadOfWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Open and never written: a wait would deadlock the bubble.
		fm, got := newInboxMesh(t, make(chan Inbound), WithCyclesLimit(3))
		require.NoError(t, fm.ComponentByName("double").InputByName("in").PutPayloads(1))
		ri, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, [][]any{{2}}, *got)
		assert.Equal(t, 3, ri.Cycles.Len())
	})
}

func TestInbox_DeliveryFailures(t *testing.T) {
	tests := []struct {
		name    string
		msg     Inbound
		wantMsg string
	}{
		{"unknown component", Inbound{Component: "nope", Port: "in", Signals: signal.NewGroup(1)}, `component "nope" not found`},
		{"unknown port", Inbound{Component: "double", Port: "nope", Signals: signal.NewGroup(1)}, `no input port "nope"`},
		{"output port", Inbound{Component: "double", Port: "out", Signals: signal.NewGroup(1)}, `no input port "out"`},
		{"nil signals", Inbound{Component: "double", Port: "in"}, "nil signals"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inbox := make(chan Inbound, 2)
			inbox <- tt.msg
			inbox <- doubleMsg(1)

			fm, got := newInboxMesh(t, inbox)
			afterRun := false
			require.NoError(t, fm.SetupHooks(func(h *Hooks) {
				h.AfterRun(func(context.Context, *FMesh) error { afterRun = true; return nil })
			}))

			_, err := fm.Run(context.Background())
			require.ErrorIs(t, err, ErrInboxDeliveryFailed)
			require.ErrorContains(t, err, tt.wantMsg)
			assert.Empty(t, *got, "no cycle runs after a failed delivery")
			assert.True(t, afterRun)
			assert.Len(t, inbox, 1, "the message after the failing one is not read")
		})
	}
}

type inboxCtxKey struct{}

func TestInbox_OnSignalsAddedGetsTheRunContext(t *testing.T) {
	t.Run("context", func(t *testing.T) {
		inbox := make(chan Inbound, 1)
		inbox <- doubleMsg(1)
		close(inbox)

		fm, _ := newInboxMesh(t, inbox)
		var seen any
		require.NoError(t, fm.ComponentByName("double").InputByName("in").SetupHooks(func(h *port.Hooks) {
			h.OnSignalsAdded(func(ctx context.Context, _ *port.SignalsAddedContext) error {
				seen = ctx.Value(inboxCtxKey{})
				return nil
			})
		}))

		_, err := fm.Run(context.WithValue(context.Background(), inboxCtxKey{}, "run"))
		require.NoError(t, err)
		assert.Equal(t, "run", seen)
	})

	t.Run("hook failure", func(t *testing.T) {
		inbox := make(chan Inbound, 1)
		inbox <- doubleMsg(1)

		fm, _ := newInboxMesh(t, inbox)
		in := fm.ComponentByName("double").InputByName("in")
		boom := errors.New("boom")
		require.NoError(t, in.SetupHooks(func(h *port.Hooks) {
			h.OnSignalsAdded(func(context.Context, *port.SignalsAddedContext) error { return boom })
		}))

		_, err := fm.Run(context.Background())
		require.ErrorIs(t, err, ErrInboxDeliveryFailed)
		require.ErrorIs(t, err, boom)
		assert.False(t, in.HasSignals(), "the put is undone")
	})
}

func TestInbox_EmptyGroupDeliversNothing(t *testing.T) {
	inbox := make(chan Inbound, 1)
	inbox <- Inbound{Component: "double", Port: "in", Signals: signal.NewGroup()}
	close(inbox)

	fm, got := newInboxMesh(t, inbox)
	hookCalls := 0
	require.NoError(t, fm.ComponentByName("double").InputByName("in").SetupHooks(func(h *port.Hooks) {
		h.OnSignalsAdded(func(context.Context, *port.SignalsAddedContext) error { hookCalls++; return nil })
	}))
	_, err := fm.Run(context.Background())
	require.NoError(t, err)
	assert.Empty(t, *got)
	assert.Zero(t, hookCalls)
}

// newJoinMesh builds a component that waits, keeping its inputs, until both
// "a" and "b" have a signal: the livelock false positive the inbox resolves.
func newJoinMesh(t *testing.T, inbox <-chan Inbound) (mesh *FMesh, joined *[]any) {
	t.Helper()
	var got []any
	join := mustNewComponent("join",
		component.WithInputs("a", "b"),
		component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
			if !this.Inputs().AllHaveSignals() {
				return component.ErrWaitKeepingInputs
			}
			a, _ := this.InputByName("a").Signals().FirstPayload()
			b, _ := this.InputByName("b").Signals().FirstPayload()
			got = append(got, []any{a, b})
			return nil
		}))
	fm := mustNewFMesh("join", WithInbox(inbox), WithUnlimitedTime())
	require.NoError(t, fm.AddComponents(join))
	require.NoError(t, join.InputByName("a").PutPayloads("a"))
	return fm, &got
}

func TestInbox_LivelockedMeshWaits(t *testing.T) {
	t.Run("message unblocks the waiter", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			inbox := make(chan Inbound)
			fm, got := newJoinMesh(t, inbox)

			done := make(chan error)
			go func() {
				_, err := fm.Run(context.Background())
				done <- err
			}()

			synctest.Wait()
			select {
			case err := <-done:
				t.Fatalf("Run returned while the inbox was open: %v", err)
			default:
			}
			inbox <- Inbound{Component: "join", Port: "b", Signals: signal.NewGroup("b")}
			close(inbox)

			require.NoError(t, <-done)
			assert.Equal(t, []any{[]any{"a", "b"}}, *got)
		})
	})

	t.Run("closed inbox reports the livelock", func(t *testing.T) {
		inbox := make(chan Inbound)
		close(inbox)
		fm, got := newJoinMesh(t, inbox)
		_, err := fm.Run(context.Background())
		require.ErrorIs(t, err, ErrLivelockDetected)
		assert.Empty(t, *got)
	})
}

// runAsync starts Run on its own goroutine and returns where its result lands.
func runAsync(ctx context.Context, fm *FMesh) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := fm.Run(ctx)
		done <- err
	}()
	return done
}

func TestInbox_MessageSentDuringACycleLandsAtTheNextBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inbox := make(chan Inbound, 4)
		started, release := make(chan struct{}), make(chan struct{})
		var got [][]any
		gate := mustNewComponent("gate",
			component.WithInputs("in"),
			component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
				got = append(got, slices.Collect(this.InputByName("in").Signals().Payloads()))
				if len(got) == 1 {
					close(started)
					<-release
				}
				return nil
			}))
		fm := mustNewFMesh("gate", WithInbox(inbox), WithUnlimitedTime())
		require.NoError(t, fm.AddComponents(gate))
		require.NoError(t, gate.InputByName("in").PutPayloads(1))

		var ri *RuntimeInfo
		done := make(chan error, 1)
		go func() {
			var err error
			ri, err = fm.Run(context.Background())
			done <- err
		}()

		<-started
		inbox <- Inbound{Component: "gate", Port: "in", Signals: signal.NewGroup(2)}
		close(inbox)
		close(release)

		require.NoError(t, <-done)
		assert.Equal(t, [][]any{{1}, {2}}, got, "the message is not mixed into the running cycle")
		assert.Equal(t, 3, ri.Cycles.Len())
	})
}

func TestInbox_WaitedMessageFailsDelivery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inbox := make(chan Inbound)
		fm, _ := newInboxMesh(t, inbox)
		done := runAsync(context.Background(), fm)

		synctest.Wait() // Run is blocked on the inbox
		inbox <- Inbound{Component: "nope", Port: "in", Signals: signal.NewGroup(1)}
		require.ErrorIs(t, <-done, ErrInboxDeliveryFailed)
	})
}

func TestInbox_LivelockedMeshWaitsAgainAfterAnUnhelpfulMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inbox := make(chan Inbound)
		fm, joined := newJoinMesh(t, inbox)
		done := runAsync(context.Background(), fm)

		synctest.Wait()
		inbox <- Inbound{Component: "join", Port: "a", Signals: signal.NewGroup("a2")}
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("Run returned after a message that did not unblock the waiter: %v", err)
		default:
		}
		assert.Empty(t, *joined)

		inbox <- Inbound{Component: "join", Port: "b", Signals: signal.NewGroup("b")}
		close(inbox)
		require.NoError(t, <-done)
		assert.Equal(t, []any{[]any{"a", "b"}}, *joined)
	})
}

func TestInbox_Rerun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inbox := make(chan Inbound)
		fm, got := newInboxMesh(t, inbox)

		// Run 1: canceled while waiting on the open inbox.
		ctx, cancel := context.WithCancel(context.Background())
		done := runAsync(ctx, fm)
		synctest.Wait()
		cancel()
		require.ErrorIs(t, <-done, ErrRunCanceled)

		// Run 2: the same open inbox is read again.
		done = runAsync(context.Background(), fm)
		synctest.Wait()
		inbox <- doubleMsg(1)
		close(inbox)
		require.NoError(t, <-done)
		assert.Equal(t, [][]any{{2}}, *got)

		// Run 3: the closed inbox means no waiting at all.
		ri, err := fm.Run(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 1, ri.Cycles.Len())
	})
}

func TestInbox_WaitsBelowTheCycleLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inbox := make(chan Inbound)
		// Cycles 1-2 process the seed, cycle 3 is empty and below the limit, so
		// the mesh waits; the message's first cycle is cycle 4, the limit.
		fm, _ := newInboxMesh(t, inbox, WithCyclesLimit(4))
		require.NoError(t, fm.ComponentByName("double").InputByName("in").PutPayloads(1))
		done := runAsync(context.Background(), fm)

		synctest.Wait()
		inbox <- doubleMsg(2)
		require.ErrorIs(t, <-done, ErrReachedMaxAllowedCycles)
	})
}
