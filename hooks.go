package fmesh

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/cycle"
	"github.com/hovsep/fmesh/internal/hook"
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

// validateMeshStructure runs before every run, so components added between runs
// are validated too. Components are validated in name order so errors are
// deterministic.
func validateMeshStructure(_ context.Context, fm *FMesh) error {
	if fm.Components().IsEmpty() {
		return ErrNoComponents
	}
	for c := range fm.Components().All() {
		if err := validateComponentStructure(fm, c); err != nil {
			return err
		}
	}
	return nil
}

func validateComponentStructure(fm *FMesh, c *component.Component) error {
	if c.ParentMesh() != fm {
		return fmt.Errorf("component %q has wrong parent mesh", c.Name())
	}
	for p := range c.Outputs().All() {
		if p.ParentComponent() != c {
			return fmt.Errorf("output port %q has wrong parent component in component %q", p.Name(), c.Name())
		}
		for dest := range p.Pipes().All() {
			destComponent, ok := dest.ParentComponent().(*component.Component)
			if !ok || destComponent == nil {
				return fmt.Errorf("destination port %q has invalid parent component", dest.Name())
			}
			if destComponent.ParentMesh() != fm {
				return fmt.Errorf("destination component %q belongs to a different mesh", destComponent.Name())
			}
		}
	}
	return nil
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
