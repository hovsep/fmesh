package port

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/hovsep/fmesh/internal/collection"
)

// Pipe is a single wiring edge, from an output port to an input port.
type Pipe struct {
	From *Port
	To   *Port
}

// PipeTo connects this port to destination ports.
// Flushing fans out the same *Signal pointers to every destination, so
// payloads must be treated as immutable by all receiving components.
// Every destination is validated, and checked against the lock, before any
// pipe is made, so a refused call changes nothing. A failing pipe hook removes
// that pipe; pipes made earlier in the call stay.
// While the mesh of either end runs, it fails with fmesh.ErrStructureLocked.
func (p *Port) PipeTo(destPorts ...*Port) error {
	for _, destPort := range destPorts {
		if err := validatePipe(p, destPort); err != nil {
			return fmt.Errorf("pipe validation failed: %w", err)
		}
		if p.locked() || destPort.locked() {
			return fmt.Errorf("%w: cannot pipe %s.%s -> %s.%s",
				collection.ErrLocked, p.ComponentName(), p.Name(), destPort.ComponentName(), destPort.Name())
		}
	}
	for _, destPort := range destPorts {
		p.pipes.add(destPort)
		destPort.pipes.add(p)

		if err := p.triggerPipeHooks(destPort); err != nil {
			p.pipes.removeLast(destPort)
			destPort.pipes.removeLast(p)
			return err
		}
	}
	return nil
}

// triggerPipeHooks fires OnOutboundPipe on this port, then OnInboundPipe on the
// destination. Wiring happens before there is a run to cancel, so the pipe hooks
// get context.Background() like every other construction-time hook.
func (p *Port) triggerPipeHooks(destPort *Port) error {
	if err := p.hooks.onOutboundPipe.Trigger(context.Background(), &OutboundPipeContext{
		SourcePort:      p,
		DestinationPort: destPort,
	}); err != nil {
		return fmt.Errorf("onOutboundPipe hook failed: %w", err)
	}
	if err := destPort.hooks.onInboundPipe.Trigger(context.Background(), &InboundPipeContext{
		DestinationPort: destPort,
		SourcePort:      p,
	}); err != nil {
		return fmt.Errorf("onInboundPipe hook failed: %w", err)
	}
	return nil
}

// Unpipe removes one pipe from this port to each destination: the reverse of
// PipeTo, so a pair piped twice needs two Unpipe calls (or UnpipeAll). Every
// destination is checked first, and on ErrNotPiped, a wrong direction or a nil
// port nothing is removed. While the mesh of either end runs it fails with
// fmesh.ErrStructureLocked.
//
// OnOutboundUnpipe on this port and OnInboundUnpipe on the destination run
// once every pipe of the call is removed, one pair per pipe, as observers:
// their errors are joined and returned, and the pipes stay removed.
func (p *Port) Unpipe(destPorts ...*Port) error {
	// Checked against what is left, so naming a destination twice needs two pipes.
	remaining := slices.Clone(p.pipes.raw())
	for _, destPort := range destPorts {
		if err := p.checkUnpipe(destPort); err != nil {
			return err
		}
		i := slices.Index(remaining, destPort)
		if i < 0 {
			return p.errNotPiped(destPort)
		}
		remaining = slices.Delete(remaining, i, i+1)
	}
	return p.unpipe(destPorts)
}

// UnpipeAll removes every pipe from this port to each destination, however
// many times the pair was piped. It fails as Unpipe does, ErrNotPiped included
// for a destination with no pipe, and runs the unpipe hooks once per removed
// pipe.
func (p *Port) UnpipeAll(destPorts ...*Port) error {
	var removed []*Port
	for _, destPort := range destPorts {
		if err := p.checkUnpipe(destPort); err != nil {
			return err
		}
		if slices.Contains(removed, destPort) {
			continue // already counted every pipe to it
		}
		n := p.pipes.Count(func(q *Port) bool { return q == destPort })
		if n == 0 {
			return p.errNotPiped(destPort)
		}
		for range n {
			removed = append(removed, destPort)
		}
	}
	return p.unpipe(removed)
}

// checkUnpipe validates one destination of Unpipe or UnpipeAll.
func (p *Port) checkUnpipe(destPort *Port) error {
	if err := validatePipe(p, destPort); err != nil {
		return fmt.Errorf("unpipe validation failed: %w", err)
	}
	if p.locked() || destPort.locked() {
		return fmt.Errorf("%w: cannot unpipe %s.%s -> %s.%s",
			collection.ErrLocked, p.ComponentName(), p.Name(), destPort.ComponentName(), destPort.Name())
	}
	return nil
}

func (p *Port) errNotPiped(destPort *Port) error {
	return fmt.Errorf("%w: %s.%s -> %s.%s", ErrNotPiped, p.ComponentName(), p.Name(), destPort.ComponentName(), destPort.Name())
}

// unpipe removes one pipe per entry of destPorts, all checked to exist, then
// fires the unpipe hooks. Every pipe goes before any hook fires, so a hook
// that changes the wiring cannot pull a pipe out from under the rest of the
// call.
func (p *Port) unpipe(destPorts []*Port) error {
	for _, destPort := range destPorts {
		p.pipes.setPorts(removeFirst(p.pipes.raw(), destPort))
		destPort.pipes.setPorts(removeFirst(destPort.pipes.raw(), p))
	}
	var hookErrs []error
	for _, destPort := range destPorts {
		if err := p.triggerUnpipeHooks(destPort); err != nil {
			hookErrs = append(hookErrs, err)
		}
	}
	return errors.Join(hookErrs...)
}

// lockedPeer returns a port at the far end of one of p's pipes whose mesh is
// running, or nil.
func (p *Port) lockedPeer() *Port {
	for _, other := range p.pipes.raw() {
		if other.locked() {
			return other
		}
	}
	return nil
}

// dropPipes removes every pipe into or out of p, from both ends. The only
// errors it returns come from unpipe hooks: callers check the lock first.
func (p *Port) dropPipes() error {
	others := slices.Clone(p.pipes.raw())
	if p.IsOutput() {
		return p.Unpipe(others...)
	}
	var errs []error
	for _, src := range others {
		errs = append(errs, src.Unpipe(p))
	}
	return errors.Join(errs...)
}

// removeFirst returns ports without the first occurrence of target, in a new
// slice: a traversal of the old one keeps its snapshot. Ports without target
// come back unchanged.
func removeFirst(ports []*Port, target *Port) []*Port {
	i := slices.Index(ports, target)
	if i < 0 {
		return ports
	}
	return slices.Delete(slices.Clone(ports), i, i+1)
}

// triggerUnpipeHooks fires OnOutboundUnpipe on this port, then OnInboundUnpipe
// on the destination, every hook of both, and joins their errors.
func (p *Port) triggerUnpipeHooks(destPort *Port) error {
	var errs []error
	if err := p.hooks.onOutboundUnpipe.TriggerAll(context.Background(), &OutboundPipeContext{
		SourcePort:      p,
		DestinationPort: destPort,
	}); err != nil {
		errs = append(errs, fmt.Errorf("onOutboundUnpipe hook failed: %w", err))
	}
	if err := destPort.hooks.onInboundUnpipe.TriggerAll(context.Background(), &InboundPipeContext{
		DestinationPort: destPort,
		SourcePort:      p,
	}); err != nil {
		errs = append(errs, fmt.Errorf("onInboundUnpipe hook failed: %w", err))
	}
	return errors.Join(errs...)
}

func validatePipe(srcPort, dstPort *Port) error {
	if srcPort == nil || dstPort == nil {
		return ErrNilPort
	}

	// Pipes must go from output to input
	if !srcPort.IsOutput() || !dstPort.IsInput() {
		return ErrInvalidPipeDirection
	}

	return nil
}

// MultiPipe wires several 1:1 connections and says which one failed. A nil port
// is reported rather than panicked on: the usual cause is a port name that does
// not exist, and the name is what the caller needs told.
func MultiPipe(pipes ...Pipe) error {
	for _, p := range pipes {
		if p.From == nil || p.To == nil {
			return fmt.Errorf("cannot pipe: %s", p)
		}
		if err := p.From.PipeTo(p.To); err != nil {
			return fmt.Errorf("piping %s: %w", p, err)
		}
	}
	return nil
}

// MultiUnpipe removes several 1:1 pipes, the reverse of MultiPipe, and says
// which one failed. Pipes removed before the failing one stay removed.
func MultiUnpipe(pipes ...Pipe) error {
	for _, p := range pipes {
		if p.From == nil || p.To == nil {
			return fmt.Errorf("cannot unpipe: %s", p)
		}
		if err := p.From.Unpipe(p.To); err != nil {
			return fmt.Errorf("unpiping %s: %w", p, err)
		}
	}
	return nil
}

// MultiUnpipeAll removes every pipe of several 1:1 pairs, as UnpipeAll does,
// and says which one failed. Pairs removed before the failing one stay removed.
func MultiUnpipeAll(pipes ...Pipe) error {
	for _, p := range pipes {
		if p.From == nil || p.To == nil {
			return fmt.Errorf("cannot unpipe: %s", p)
		}
		if err := p.From.UnpipeAll(p.To); err != nil {
			return fmt.Errorf("unpiping %s: %w", p, err)
		}
	}
	return nil
}

// String describes the edge, naming whichever end is missing.
func (p Pipe) String() string {
	return fmt.Sprintf("%s -> %s", portName(p.From), portName(p.To))
}

// Pair is a source and destination port, for forwarding rather than piping.
type Pair struct {
	From *Port
	To   *Port
}

// MultiForward forwards signals across several 1:1 pairs, reporting nil ports
// and naming the pair that failed, as MultiPipe does.
func MultiForward(ctx context.Context, pairs ...Pair) error {
	for _, pair := range pairs {
		if pair.From == nil || pair.To == nil {
			return fmt.Errorf("cannot forward: %s", pair)
		}
		if err := ForwardSignals(ctx, pair.From, pair.To); err != nil {
			return fmt.Errorf("forwarding %s: %w", pair, err)
		}
	}
	return nil
}

// String describes the pair, naming whichever end is missing.
func (p Pair) String() string {
	return fmt.Sprintf("%s -> %s", portName(p.From), portName(p.To))
}

func portName(p *Port) string {
	if p == nil {
		return "<missing port>"
	}
	return p.Name()
}
