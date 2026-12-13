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

// ComponentRemovedContext provides context when a component is removed from the mesh.
type ComponentRemovedContext struct {
	FMesh     *FMesh
	Component *component.Component
}

// Hooks is a registry of all hook types for FMesh.
type Hooks struct {
	onComponentAdded   *hook.Group[*ComponentAddedContext]
	onComponentRemoved *hook.Group[*ComponentRemovedContext]
	beforeRun          *hook.Group[*FMesh]
	afterRun           *hook.Group[*FMesh]
	beforeCycle        *hook.Group[*CycleContext]
	afterCycle         *hook.Group[*CycleContext]
}

// newHooks creates a new hooks registry with default hooks.
func newHooks() *Hooks {
	return &Hooks{
		onComponentAdded:   hook.NewGroup[*ComponentAddedContext](),
		onComponentRemoved: hook.NewGroup[*ComponentRemovedContext](),
		beforeRun:          hook.NewGroup[*FMesh]().Add(validateMeshStructure),
		afterRun:           hook.NewGroup[*FMesh](),
		beforeCycle:        hook.NewGroup[*CycleContext](),
		afterCycle:         hook.NewGroup[*CycleContext]().Add(logActivationResults),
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
// between two ports, before or after their components join a mesh. Both ends
// record every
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

// validatePipes checks that every pipe into or out of c ends on a port this
// mesh holds. Ports without pipes are skipped before their pipes are walked,
// so a run of a big, sparsely wired mesh does not pay an iterator per port.
func (fm *FMesh) validatePipes(c *component.Component) error {
	for _, ports := range [2]*port.Collection{c.Outputs(), c.Inputs()} {
		for p := range ports.All() {
			if !p.HasPipes() {
				continue
			}
			for peer := range p.Pipes().All() {
				if !fm.holds(peer) {
					return fmt.Errorf("pipe %s: %s is not a port of this mesh", pipeName(p, peer), portPath(peer))
				}
			}
		}
	}
	return nil
}

// holds reports whether p is a port of a component in this mesh. It compares
// identities, not names: a same-named port of another mesh is not this mesh's.
func (fm *FMesh) holds(p *port.Port) bool {
	c := fm.Components().ByName(p.ComponentName())
	return c != nil && (c.Inputs().ByName(p.Name()) == p || c.Outputs().ByName(p.Name()) == p)
}

// pipeName names the pipe between p and peer by its ends, source first.
func pipeName(p, peer *port.Port) string {
	if p.IsInput() {
		p, peer = peer, p
	}
	return portPath(p) + " -> " + portPath(peer)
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

// OnComponentRemoved registers a hook called after each component RemoveComponents
// removes. The component is already detached and unpiped, and still holds its
// ports, signals and state.
func (h *Hooks) OnComponentRemoved(fn func(context.Context, *ComponentRemovedContext) error) *Hooks {
	h.onComponentRemoved.Add(fn)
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
