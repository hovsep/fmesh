package port

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/meta"
	"github.com/hovsep/fmesh/signal"
)

// emptyGroup is shared by every cleared port: groups are copy-on-write.
var emptyGroup = signal.NewGroup()

// Direction represents the direction of a port.
type Direction int

const (
	// DirectionUndefined is the zero value; a port with this direction is misconfigured.
	DirectionUndefined Direction = iota
	// DirectionIn is the direction for input ports.
	DirectionIn
	// DirectionOut is the direction for output ports.
	DirectionOut
)

// Option is a functional option for configuring a port during construction.
type Option func(*Port) error

// Port defines a connectivity point of a component.
type Port struct {
	name        string
	direction   Direction
	description string
	meta        *meta.Meta
	signals     *signal.Group
	// pipes holds the ports at the other end of this port's pipes: destinations
	// for an output, sources for an input. PipeTo keeps both ends in step.
	pipes *Group
	hooks *Hooks
	// owner is the component side (inputs or outputs) that holds this port, set
	// and cleared by that collection's Add and Remove. Nil for a free port. An
	// input port also keeps its owner's signal counters.
	owner *Collection
}

// NewInput creates a new input port, applying any provided options.
func NewInput(name string, opts ...Option) (*Port, error) {
	return newPort(DirectionIn, name, opts...)
}

// NewOutput creates a new output port, applying any provided options.
func NewOutput(name string, opts ...Option) (*Port, error) {
	return newPort(DirectionOut, name, opts...)
}

func newPort(direction Direction, name string, opts ...Option) (*Port, error) {
	p := &Port{
		name:      name,
		direction: direction,
		meta:      meta.New(),
		pipes:     newGroup(),
		signals:   signal.NewGroup(),
		hooks:     newHooks(),
	}
	for _, opt := range opts {
		if err := opt(p); err != nil {
			return nil, fmt.Errorf("port %q option failed: %w", name, err)
		}
	}
	return p, nil
}

// WithDescription is a port option that sets the description.
func WithDescription(description string) Option {
	return func(p *Port) error {
		p.description = description
		return nil
	}
}

// WithHooks is a port option that registers hooks during creation.
func WithHooks(configure func(*Hooks)) Option {
	return func(p *Port) error {
		configure(p.hooks)
		return nil
	}
}

// WithMeta is a port constructor option that adds or updates one metadata entry.
func WithMeta[T meta.Value](key string, value T) Option {
	return func(p *Port) error {
		p.meta.Set(key, value)
		return nil
	}
}

// Name returns the port's name.
func (p *Port) Name() string {
	return p.name
}

// Description returns the port's description.
func (p *Port) Description() string {
	return p.description
}

// Direction returns the port's direction (input or output).
func (p *Port) Direction() Direction {
	return p.direction
}

// IsInput returns true if the port is an input port.
func (p *Port) IsInput() bool {
	return p.direction == DirectionIn
}

// IsOutput returns true if the port is an output port.
func (p *Port) IsOutput() bool {
	return p.direction == DirectionOut
}

// Meta returns the port's metadata store.
func (p *Port) Meta() *meta.Meta {
	return p.meta
}

// Pipes returns the ports at the other end of this port's pipes: the
// destinations of an output port, the sources of an input port. A port piped
// twice to the same destination appears twice, on both ends.
func (p *Port) Pipes() *Group {
	p.mustExist()
	return p.pipes
}

// setSignals is the only writer of p.signals, so it keeps the owner's counters
// in step with every put, rollback, clear and flush.
func (p *Port) setSignals(signalsGroup *signal.Group) {
	before := p.signals.Len()
	p.signals = signalsGroup
	if p.owner != nil && p.direction == DirectionIn {
		p.owner.track(before, signalsGroup.Len())
	}
}

// mustExist panics with ErrNilPort on a nil receiver, naming the usual cause (a
// lookup by an unknown name) instead of a nil dereference frames later.
func (p *Port) mustExist() {
	if p == nil {
		panic(ErrNilPort)
	}
}

// Signals returns all signals in the port.
func (p *Port) Signals() *signal.Group {
	p.mustExist()
	return p.signals
}

// PutSignals adds signals to the port.
// When the OnSignalsAdded hook fails, the port is restored to its previous state.
//
// Seeding a mesh happens before there is a run to cancel, so this takes no
// context and the OnSignalsAdded hook receives context.Background(). Delivery
// during a run goes through Flush or PutSignalGroupsContext, which pass the run
// context along.
func (p *Port) PutSignals(signals ...*signal.Signal) error {
	p.mustExist()
	return p.putSignals(context.Background(), signals)
}

// PutSignalGroupsContext is PutSignalGroups with a context, which the
// OnSignalsAdded hook receives. It is for code that delivers signals during a run on the run's
// own goroutine, such as the mesh inbox. Like every port method it is not safe
// for concurrent use: never call it from another goroutine while the mesh runs.
func (p *Port) PutSignalGroupsContext(ctx context.Context, signalGroups ...*signal.Group) error {
	p.mustExist()
	for _, group := range signalGroups {
		if err := p.putSignals(ctx, signalsOf(group)); err != nil {
			return err
		}
	}
	return nil
}

// PutPayloads creates signals from given payloads.
// When the OnSignalsAdded hook fails, the port is restored to its previous state.
func (p *Port) PutPayloads(payloads ...any) error {
	p.mustExist()
	return p.putSignals(context.Background(), signalsOf(signal.NewGroup(payloads...)))
}

// signalsOf copies a group's signals into a slice sized in one allocation.
func signalsOf(g *signal.Group) []*signal.Signal {
	return slices.AppendSeq(make([]*signal.Signal, 0, g.Len()), g.All())
}

// putSignals adds signals to the port and triggers the OnSignalsAdded hook,
// rolling the port back when the hook fails.
func (p *Port) putSignals(ctx context.Context, signals []*signal.Signal) error {
	previousSignals := p.Signals()
	p.setSignals(previousSignals.With(signals...))

	// The hook context escapes to the heap whether or not anything reads it, so
	// the common case of no hook must not reach the composite literal (this runs
	// once per pipe delivery, per cycle).
	if p.hooks.onSignalsAdded.IsEmpty() {
		return nil
	}

	if err := p.hooks.onSignalsAdded.Trigger(ctx, &SignalsAddedContext{
		Port:         p,
		SignalsAdded: signals,
	}); err != nil {
		p.setSignals(previousSignals)
		return fmt.Errorf("onSignalsAdded hook failed: %w", err)
	}

	return nil
}

// PutSignalGroups adds all signals from signal groups.
func (p *Port) PutSignalGroups(signalGroups ...*signal.Group) error {
	// Guarded here as well as in PutSignals: with no groups the loop never runs,
	// and a nil port would report success.
	p.mustExist()

	for _, group := range signalGroups {
		if err := p.putSignals(context.Background(), signalsOf(group)); err != nil {
			return err
		}
	}
	return nil
}

// Clear removes all signals.
func (p *Port) Clear(ctx context.Context) error {
	signalsCleared := p.Signals().Len()
	p.setSignals(emptyGroup)

	// Same allocation guard as putSignals: this runs for every port on every
	// cycle, and the context struct escapes even with no hooks registered.
	if p.hooks.onClear.IsEmpty() {
		return nil
	}

	if err := p.hooks.onClear.TriggerAll(ctx, &ClearContext{
		Port:           p,
		SignalsCleared: signalsCleared,
	}); err != nil {
		return fmt.Errorf("onClear hook failed: %w", err)
	}

	return nil
}

// Flush delivers the port's signals through every pipe, then clears it (output
// ports only). Every destination receives the same *Signal pointers.
//
// Every pipe is attempted; on any failure the errors are joined and the port is
// not cleared, so a retry re-delivers to the destinations that succeeded.
func (p *Port) Flush(ctx context.Context) error {
	p.mustExist()
	if p.IsInput() {
		return fmt.Errorf("cannot flush input port %q: only output ports can be flushed", p.Name())
	}

	if !p.HasSignals() || !p.HasPipes() {
		return nil
	}

	signals := signalsOf(p.Signals())
	// The hook context escapes to the heap whether or not anything reads it, so
	// the common case of no hook must not reach the composite literal.
	notifyDelivery := !p.hooks.onSignalsDelivered.IsEmpty()

	var deliveryErrs error
	for _, outboundPort := range p.pipes.raw() {
		if err := outboundPort.putSignals(ctx, signals); err != nil {
			deliveryErrs = errors.Join(deliveryErrs, err)
			continue
		}

		if notifyDelivery {
			if err := p.hooks.onSignalsDelivered.TriggerAll(ctx, &SignalsDeliveredContext{
				SourcePort:       p,
				DestinationPort:  outboundPort,
				SignalsDelivered: signals,
			}); err != nil {
				deliveryErrs = errors.Join(deliveryErrs, fmt.Errorf("onSignalsDelivered hook failed: %w", err))
			}
		}
	}
	if deliveryErrs != nil {
		return deliveryErrs
	}
	return p.Clear(ctx)
}

// HasSignals returns true if the port has any signals.
func (p *Port) HasSignals() bool {
	return !p.Signals().IsEmpty()
}

// HasPipes says whether a port has pipes: destinations for an output, sources
// for an input.
func (p *Port) HasPipes() bool {
	return !p.Pipes().IsEmpty()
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

// ForwardSignals copies all signals from source to destination port without clearing source.
// The same *Signal pointers are shared with the destination; payloads must be
// treated as immutable because downstream components activate concurrently.
func ForwardSignals(ctx context.Context, source, dest *Port) error {
	return dest.putSignals(ctx, signalsOf(source.Signals()))
}

// ForwardWithFilter copies signals that pass filter function from source to dest port.
func ForwardWithFilter(ctx context.Context, source, dest *Port, p signal.Predicate) error {
	return dest.putSignals(ctx, signalsOf(source.Signals().Filter(p)))
}

// ForwardWithMap applies mapperFunc to each signal and copies it to the dest port.
func ForwardWithMap(ctx context.Context, source, dest *Port, mapperFunc signal.Mapper) error {
	return dest.putSignals(ctx, signalsOf(source.Signals().Map(mapperFunc)))
}

// locked reports whether the port's mesh is running, which freezes its pipes.
func (p *Port) locked() bool {
	return p.owner != nil && p.owner.locked()
}

// ComponentName returns the name of the component the port belongs to, or ""
// for a port that belongs to none.
func (p *Port) ComponentName() string {
	if p.owner == nil {
		return ""
	}
	return p.owner.ownerName()
}

// SetupHooks registers port hooks using a closure. While the port's mesh runs it
// fails with fmesh.ErrStructureLocked and registers nothing: hooks fire on
// activation goroutines and in the drain, so registering one then would race.
func (p *Port) SetupHooks(configure func(*Hooks)) error {
	if p.locked() {
		return fmt.Errorf("%w: cannot set up hooks of port %s.%s", collection.ErrLocked, p.ComponentName(), p.name)
	}
	configure(p.hooks)
	return nil
}
