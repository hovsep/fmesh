package fmesh

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/cycle"
	"github.com/hovsep/fmesh/internal/hook"
	"github.com/hovsep/fmesh/port"
)

// CycleContext provides context for cycle-level hooks.
type CycleContext struct {
	FMesh *FMesh
	Cycle *cycle.Cycle
}

// ComponentAddedContext provides context when a component is added to the mesh.
type ComponentAddedContext struct {
	FMesh     *FMesh
	Component *component.Component
}

// Hooks is a registry of all hook types for FMesh.
type Hooks struct {
	onComponentAdded *hook.Group[*ComponentAddedContext]
	beforeRun        *hook.Group[*FMesh]
	afterRun         *hook.Group[*FMesh]
	beforeCycle      *hook.Group[*CycleContext]
	afterCycle       *hook.Group[*CycleContext]
}

// newHooks creates a new hooks registry with default hooks.
func newHooks() *Hooks {
	return &Hooks{
		onComponentAdded: hook.NewGroup[*ComponentAddedContext](),
		beforeRun:        hook.NewGroup[*FMesh]().Add(validateMeshStructure),
		afterRun:         hook.NewGroup[*FMesh](),
		beforeCycle:      hook.NewGroup[*CycleContext](),
		afterCycle:       hook.NewGroup[*CycleContext]().Add(logActivationResults),
	}
}

// logActivationResults is a default afterCycle hook: when the mesh logger is
// enabled at slog.LevelDebug it logs every recorded activation result, with
// the stack of each panic, which a PanicError keeps out of its message. The
// Enabled check skips the loop for a logger that would drop the records.
func logActivationResults(ctx context.Context, cc *CycleContext) error {
	logger := cc.FMesh.logger
	if !logger.Enabled(ctx, slog.LevelDebug) {
		return nil
	}
	for ar := range cc.Cycle.ActivationResults().All() {
		attrs := []any{
			"cycle", cc.Cycle.Number(),
			"component", ar.ComponentName(),
			"activated", ar.Activated(),
			"code", ar.Code().String(),
		}
		if err := ar.Err(); err != nil {
			attrs = append(attrs, "error", err)
		}
		if panicErr, ok := errors.AsType[*component.PanicError](ar.Err()); ok {
			attrs = append(attrs, "stack", string(panicErr.StackTrace()))
		}
		logger.DebugContext(ctx, "activation result", attrs...)
	}
	return nil
}

// validateMeshStructure runs before every run, so changes made between runs
// are validated too. Components are validated in name order so errors are
// deterministic.
//
// Components and ports cannot point at the wrong container: an owning
// collection sets the link and a second owner is refused. What can still go
// wrong is a pipe with an end outside this mesh, because a pipe is made
// between two ports, before or after their components join a mesh, and a
// port removed from its component keeps its pipes. Both ends record every
// pipe, so walking outputs and inputs catches a foreign end on either side.
func validateMeshStructure(_ context.Context, fm *FMesh) error {
	if fm.Components().IsEmpty() {
		return ErrNoComponents
	}
	for c := range fm.Components().All() {
		if err := fm.validatePipes(c); err != nil {
			return err
		}
	}
	return nil
}

// validatePipes checks both ends of every pipe into or out of c. Ports without
// pipes are skipped before their pipes are walked, so a run of a big, sparsely
// wired mesh does not pay an iterator per port.
func (fm *FMesh) validatePipes(c *component.Component) error {
	for out := range c.Outputs().All() {
		if !out.HasPipes() {
			continue
		}
		for dest := range out.Pipes().All() {
			if err := fm.validatePipeEnd(out, dest, "destination"); err != nil {
				return err
			}
		}
	}
	for in := range c.Inputs().All() {
		if !in.HasPipes() {
			continue
		}
		for src := range in.Pipes().All() {
			if err := fm.validatePipeEnd(src, in, "source"); err != nil {
				return err
			}
		}
	}
	return nil
}

// validatePipeEnd checks that one end of the pipe from -> to, its source or its
// destination, is a port of a component this mesh holds. It compares
// identities, not names: a same-named component of another mesh is not this
// mesh's.
func (fm *FMesh) validatePipeEnd(from, to *port.Port, end string) error {
	p := to
	if end == "source" {
		p = from
	}
	owner := p.ComponentName()
	if owner == "" {
		return fmt.Errorf("pipe %s: the %s belongs to no component", pipeName(from, to), end)
	}
	var held *port.Port
	if c := fm.Components().ByName(owner); c != nil {
		held = c.Inputs().ByName(p.Name())
		if end == "source" {
			held = c.Outputs().ByName(p.Name())
		}
	}
	if held != p {
		return fmt.Errorf("pipe %s: the %s is on a component that is not in this mesh", pipeName(from, to), end)
	}
	return nil
}

// pipeName names a pipe by its ends, component.port where a port has one.
func pipeName(from, to *port.Port) string {
	return portPath(from) + " -> " + portPath(to)
}

func portPath(p *port.Port) string {
	if c := p.ComponentName(); c != "" {
		return c + "." + p.Name()
	}
	return p.Name()
}

// OnComponentAdded registers a hook called after each component is successfully added to the mesh.
func (h *Hooks) OnComponentAdded(fn func(context.Context, *ComponentAddedContext) error) *Hooks {
	h.onComponentAdded.Add(fn)
	return h
}

// BeforeRun registers a hook to be called before the mesh starts running.
func (h *Hooks) BeforeRun(fn func(context.Context, *FMesh) error) *Hooks {
	h.beforeRun.Add(fn)
	return h
}

// AfterRun registers a hook to be called after the mesh finishes running.
func (h *Hooks) AfterRun(fn func(context.Context, *FMesh) error) *Hooks {
	h.afterRun.Add(fn)
	return h
}

// BeforeCycle registers a hook to be called at the beginning of each cycle.
func (h *Hooks) BeforeCycle(fn func(context.Context, *CycleContext) error) *Hooks {
	h.beforeCycle.Add(fn)
	return h
}

// AfterCycle registers a hook to be called at the end of each cycle.
func (h *Hooks) AfterCycle(fn func(context.Context, *CycleContext) error) *Hooks {
	h.afterCycle.Add(fn)
	return h
}
