package component

import (
	"context"
	"fmt"

	"github.com/hovsep/fmesh/internal/collection"
	"github.com/hovsep/fmesh/port"
)

// WithInputs is a component option that creates named input ports.
func WithInputs(portNames ...string) Option {
	return func(c *Component) error {
		return c.addPorts(port.DirectionIn, portNames...)
	}
}

// WithOutputs is a component option that creates named output ports.
func WithOutputs(portNames ...string) Option {
	return func(c *Component) error {
		return c.addPorts(port.DirectionOut, portNames...)
	}
}

// WithIndexedInputs is a component option that creates prefixed indexed input ports.
func WithIndexedInputs(prefix string, startIndex, endIndex int) Option {
	return func(c *Component) error {
		return c.addIndexedPorts(port.DirectionIn, prefix, startIndex, endIndex)
	}
}

// WithIndexedOutputs is a component option that creates prefixed indexed output ports.
func WithIndexedOutputs(prefix string, startIndex, endIndex int) Option {
	return func(c *Component) error {
		return c.addIndexedPorts(port.DirectionOut, prefix, startIndex, endIndex)
	}
}

// portSide is everything about a component's I/O that depends on which side of it
// you are on, so the input and output paths can be one implementation instead of
// two near-identical ones.
type portSide struct {
	ports    *port.Collection
	create   func(string, ...port.Option) (*port.Port, error)
	name     string // "input" or "output", for error messages
	ctorName string // the constructor to point a caller at, for error messages
}

func (c *Component) sideFor(direction port.Direction) portSide {
	if direction == port.DirectionIn {
		return portSide{c.inputPorts, port.NewInput, "input", "port.NewInput"}
	}
	return portSide{c.outputPorts, port.NewOutput, "output", "port.NewOutput"}
}

// addPorts creates ports by name on one side of the component.
func (c *Component) addPorts(direction port.Direction, portNames ...string) error {
	side := c.sideFor(direction)
	ports := make([]*port.Port, 0, len(portNames))
	for _, name := range portNames {
		p, err := side.create(name)
		if err != nil {
			return fmt.Errorf("failed to create %s port %q: %w", side.name, name, err)
		}
		ports = append(ports, p)
	}
	return c.attach(side, ports, "add")
}

// addIndexedPorts creates prefixed ports numbered startIndex..endIndex inclusive.
func (c *Component) addIndexedPorts(direction port.Direction, prefix string, startIndex, endIndex int) error {
	if startIndex > endIndex {
		return port.ErrInvalidRangeForIndexedGroup
	}

	side := c.sideFor(direction)
	ports := make([]*port.Port, 0, endIndex-startIndex+1)
	for i := startIndex; i <= endIndex; i++ {
		p, err := side.create(fmt.Sprintf("%s%d", prefix, i))
		if err != nil {
			return fmt.Errorf("failed to create indexed %s port: %w", side.name, err)
		}
		ports = append(ports, p)
	}
	return c.attach(side, ports, "add indexed")
}

// attach adds already-built ports to one side, which owns them. verb names what the
// caller was doing, and is a constant so the message costs nothing unless Add
// fails — building it eagerly cost an allocation on every port added.
func (c *Component) attach(side portSide, ports []*port.Port, verb string) error {
	if err := side.ports.Add(ports...); err != nil {
		return fmt.Errorf("failed to %s %s ports: %w", verb, side.name, err)
	}
	return nil
}

// attachPorts adds pre-built ports, rejecting any facing the wrong way.
func (c *Component) attachPorts(direction port.Direction, ports ...*port.Port) error {
	side := c.sideFor(direction)
	for _, p := range ports {
		if p.Direction() != direction {
			return fmt.Errorf("cannot attach %s port %q: it is not an %s port (create it with %s): %w",
				side.name, p.Name(), side.name, side.ctorName, port.ErrWrongPortDirection)
		}
	}
	return c.attach(side, ports, "attach")
}

// AddInputs creates input ports by name and attaches them to the component.
// Returns an error if any port cannot be created.
func (c *Component) AddInputs(portNames ...string) error {
	return c.addPorts(port.DirectionIn, portNames...)
}

// AddOutputs creates output ports by name and attaches them to the component.
// Returns an error if any port cannot be created.
func (c *Component) AddOutputs(portNames ...string) error {
	return c.addPorts(port.DirectionOut, portNames...)
}

// AddIndexedInputs creates multiple prefixed input ports and attaches them to the component.
func (c *Component) AddIndexedInputs(prefix string, startIndex, endIndex int) error {
	return c.addIndexedPorts(port.DirectionIn, prefix, startIndex, endIndex)
}

// AddIndexedOutputs creates multiple prefixed output ports and attaches them to the component.
func (c *Component) AddIndexedOutputs(prefix string, startIndex, endIndex int) error {
	return c.addIndexedPorts(port.DirectionOut, prefix, startIndex, endIndex)
}

// AttachInputPorts attaches pre-configured input ports (must be created with port.NewInput).
func (c *Component) AttachInputPorts(ports ...*port.Port) error {
	return c.attachPorts(port.DirectionIn, ports...)
}

// AttachOutputPorts attaches pre-configured output ports (must be created with port.NewOutput).
func (c *Component) AttachOutputPorts(ports ...*port.Port) error {
	return c.attachPorts(port.DirectionOut, ports...)
}

// RemoveInputs removes input ports by name, the reverse of AddInputs. Every
// pipe into a removed port is unpiped first; the port keeps its signals and
// belongs to no component afterwards. A name the component has no input port
// for is an error, and then nothing is removed. While the component's mesh
// runs it fails with fmesh.ErrStructureLocked.
func (c *Component) RemoveInputs(portNames ...string) error {
	return c.removePorts(port.DirectionIn, portNames...)
}

// RemoveOutputs removes output ports by name, the reverse of AddOutputs, and
// unpipes them first. Errors as RemoveInputs.
func (c *Component) RemoveOutputs(portNames ...string) error {
	return c.removePorts(port.DirectionOut, portNames...)
}

// RemoveIndexedInputs removes the input ports AddIndexedInputs made with the
// same arguments. Errors as RemoveInputs.
func (c *Component) RemoveIndexedInputs(prefix string, startIndex, endIndex int) error {
	return c.removeIndexedPorts(port.DirectionIn, prefix, startIndex, endIndex)
}

// RemoveIndexedOutputs removes the output ports AddIndexedOutputs made with the
// same arguments. Errors as RemoveInputs.
func (c *Component) RemoveIndexedOutputs(prefix string, startIndex, endIndex int) error {
	return c.removeIndexedPorts(port.DirectionOut, prefix, startIndex, endIndex)
}

// DetachInputPorts removes the given input ports, the reverse of
// AttachInputPorts. Errors as RemoveInputs, for a port the component does not hold.
func (c *Component) DetachInputPorts(ports ...*port.Port) error {
	return c.detachPorts(port.DirectionIn, ports...)
}

// DetachOutputPorts removes the given output ports, the reverse of
// AttachOutputPorts. Errors as RemoveInputs.
func (c *Component) DetachOutputPorts(ports ...*port.Port) error {
	return c.detachPorts(port.DirectionOut, ports...)
}

// removePorts removes ports by name from one side, all or none.
func (c *Component) removePorts(direction port.Direction, portNames ...string) error {
	side := c.sideFor(direction)
	if c.structureLocked() && len(portNames) > 0 {
		return fmt.Errorf("%w: cannot remove %s ports of component %q", collection.ErrLocked, side.name, c.name)
	}
	for _, name := range portNames {
		if side.ports.ByName(name) == nil {
			return fmt.Errorf("cannot remove %s port %q: component %q has no such port", side.name, name, c.name)
		}
	}
	return side.ports.Remove(portNames...)
}

func (c *Component) removeIndexedPorts(direction port.Direction, prefix string, startIndex, endIndex int) error {
	if startIndex > endIndex {
		return port.ErrInvalidRangeForIndexedGroup
	}
	names := make([]string, 0, endIndex-startIndex+1)
	for i := startIndex; i <= endIndex; i++ {
		names = append(names, fmt.Sprintf("%s%d", prefix, i))
	}
	return c.removePorts(direction, names...)
}

func (c *Component) detachPorts(direction port.Direction, ports ...*port.Port) error {
	side := c.sideFor(direction)
	names := make([]string, 0, len(ports))
	for _, p := range ports {
		if p == nil || side.ports.ByName(p.Name()) != p {
			return fmt.Errorf("cannot detach %s port %s: component %q does not hold it", side.name, portLabel(p), c.name)
		}
		names = append(names, p.Name())
	}
	return c.removePorts(direction, names...)
}

func portLabel(p *port.Port) string {
	if p == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%q", p.Name())
}

// Inputs returns the component's input ports.
func (c *Component) Inputs() *port.Collection {
	return c.inputPorts
}

// Outputs returns the component's output ports.
func (c *Component) Outputs() *port.Collection {
	return c.outputPorts
}

// OutputByName returns an output port by name.
func (c *Component) OutputByName(name string) *port.Port {
	return c.Outputs().ByName(name)
}

// InputByName returns an input port by name.
func (c *Component) InputByName(name string) *port.Port {
	return c.Inputs().ByName(name)
}

// FlushOutputs pushes signals out of the component outputs to pipes and clears outputs.
func (c *Component) FlushOutputs(ctx context.Context) error {
	for out := range c.outputPorts.All() {
		if err := out.Flush(ctx); err != nil {
			return fmt.Errorf("failed to flush output port %q: %w", out.Name(), err)
		}
	}
	return nil
}

// ClearInputs clears all input ports.
func (c *Component) ClearInputs(ctx context.Context) error {
	return clearPorts(ctx, "input", c.inputPorts)
}

// ClearOutputs clears all output ports.
func (c *Component) ClearOutputs(ctx context.Context) error {
	return clearPorts(ctx, "output", c.outputPorts)
}

func clearPorts(ctx context.Context, side string, ports *port.Collection) error {
	for p := range ports.All() {
		if err := p.Clear(ctx); err != nil {
			return fmt.Errorf("failed to clear %s port %q: %w", side, p.Name(), err)
		}
	}
	return nil
}

// LoopbackPipe creates a pipe between output and input ports of the component.
func (c *Component) LoopbackPipe(out, in string) error {
	outPort := c.OutputByName(out)
	if outPort == nil {
		return fmt.Errorf("LoopbackPipe: output port %q not found", out)
	}
	inPort := c.InputByName(in)
	if inPort == nil {
		return fmt.Errorf("LoopbackPipe: input port %q not found", in)
	}
	return outPort.PipeTo(inPort)
}
