package fmesh

import (
	"context"
	"errors"
	"fmt"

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
// a running mesh. Run reads the inbox only between cycles, on its own goroutine;
// an idle or livelocked mesh waits for the next message instead of stopping,
// and a closed inbox means no more input. A message that cannot be delivered
// stops the run with ErrInboxDeliveryFailed. Never send to a mesh's inbox from
// its own activation functions or hooks without a select: the send waits for a
// cycle boundary that waits for the sender. Limits, backpressure and shutdown:
// wiki page 401, "Delivering signals into a running mesh".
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
// done. It reports whether a message arrived. reason is why the mesh would
// otherwise stop: nil (nothing activated) or the livelock error.
func (fm *FMesh) waitForInbox(ctx context.Context, reason error) (Inbound, bool, error) {
	if reason == nil {
		fm.logger.DebugContext(ctx, "idle, waiting for the inbox")
	} else {
		fm.logger.DebugContext(ctx, "waiting for the inbox instead of stopping", "reason", reason)
	}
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
	if err := p.PutSignalGroupsContext(ctx, msg.Signals); err != nil {
		return fmt.Errorf("%w: port %q.%q: %w", ErrInboxDeliveryFailed, msg.Component, msg.Port, err)
	}
	return nil
}
