package fmesh

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/hovsep/fmesh/signal"
)

// Inbound is a message for a running mesh: signals to put on one input port.
// Send it on the channel given to WithInbox. The target is resolved by name when
// the message is delivered, so a wrong name fails the run then, not when sent.
type Inbound struct {
	// Component is the name of the component that receives the signals.
	Component string
	// Port is the name of one of its input ports.
	Port string
	// Signals are put on the port in order. An empty group delivers nothing;
	// a nil group fails the delivery.
	Signals *signal.Group
}

// WithInbox is an FMesh option that lets the outside world deliver signals into
// the mesh while it runs. Run reads the channel only between cycles, on its own
// goroutine, so ports are never touched from another goroutine:
//
//   - At every cycle boundary, after the drain, Run delivers the messages already
//     waiting on the channel, in channel order, before the next cycle starts.
//   - When the mesh would stop because nothing activated, or because of a
//     livelock, Run blocks on the channel instead, until a message arrives, the
//     context is done or the channel is closed. Waiting runs no cycle.
//   - A closed channel means "no more input": the mesh stops as it would without
//     an inbox. The mesh never closes the channel; its sender does.
//
// A message for an unknown component or input port, a nil Signals group or a
// failing OnSignalsAdded hook stops the run with ErrInboxDeliveryFailed.
//
// The channel's buffer is the backpressure: a sender blocks while it is full.
// When Run returns, nothing reads the channel any more, so cancel whatever
// context your senders select on, or they can block forever.
//
// A mesh that waits on its inbox usually needs WithUnlimitedTime, and
// WithUnlimitedCycles or a high cycle limit: every burst of input runs cycles.
// At the cycle limit the mesh stops instead of waiting.
func WithInbox(inbox <-chan Inbound) Option {
	return func(fm *FMesh) error {
		if inbox == nil {
			return errors.New("inbox must not be nil")
		}
		fm.config.Inbox = inbox
		return nil
	}
}

// deliverWaiting delivers the messages already waiting on the inbox, and at
// least tries one, so an unbuffered inbox with a blocked sender delivers too.
// It reads no more than that, so a sender faster than the mesh cannot keep a
// cycle from starting. A closed inbox stops being read for the rest of the run.
func (fm *FMesh) deliverWaiting(ctx context.Context) error {
	if fm.inbox == nil {
		return nil
	}
	for range max(len(fm.inbox), 1) {
		select {
		case msg, ok := <-fm.inbox:
			if !ok {
				fm.inbox = nil
				return nil
			}
			if err := fm.deliver(ctx, msg); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

// waitForInbox blocks until a message arrives, the inbox is closed or ctx is
// done. It reports whether a message arrived.
func (fm *FMesh) waitForInbox(ctx context.Context) (Inbound, bool, error) {
	fm.LogDebug("idle, waiting for the inbox")
	select {
	case msg, ok := <-fm.inbox:
		if !ok {
			fm.inbox = nil
		}
		return msg, ok, nil
	case <-ctx.Done():
		return Inbound{}, false, fm.contextError(ctx)
	}
}

// deliver puts one inbound message on its target input port.
func (fm *FMesh) deliver(ctx context.Context, msg Inbound) error {
	c := fm.components.ByName(msg.Component)
	if c == nil {
		return fmt.Errorf("%w: component %q not found", ErrInboxDeliveryFailed, msg.Component)
	}
	p := c.InputByName(msg.Port)
	if p == nil {
		return fmt.Errorf("%w: component %q has no input port %q", ErrInboxDeliveryFailed, msg.Component, msg.Port)
	}
	if msg.Signals == nil {
		return fmt.Errorf("%w: message for %q.%q has nil signals", ErrInboxDeliveryFailed, msg.Component, msg.Port)
	}
	if msg.Signals.Len() == 0 {
		return nil
	}
	signals := slices.AppendSeq(make([]*signal.Signal, 0, msg.Signals.Len()), msg.Signals.All())
	if err := p.PutSignalsContext(ctx, signals...); err != nil {
		return fmt.Errorf("%w: port %q.%q: %w", ErrInboxDeliveryFailed, msg.Component, msg.Port, err)
	}
	return nil
}
