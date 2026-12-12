package fmesh

import (
	"errors"
	"log/slog"
)

// Logger returns the mesh logger: the one given to WithLogger with the "mesh"
// attribute added, so it is not the same *slog.Logger that was passed in.
func (fm *FMesh) Logger() *slog.Logger {
	return fm.logger
}

// newDefaultLogger returns the logger a mesh uses when no WithLogger option is
// given: it discards every record, so a mesh writes nothing unless asked to.
func newDefaultLogger(meshName string) *slog.Logger {
	return slog.New(slog.DiscardHandler).With("mesh", meshName)
}

// WithLogger is an FMesh option that sets the mesh logger. The mesh adds the
// "mesh" attribute to it, so pass a base logger, not another mesh's Logger(),
// or the attribute appears twice. Components without a logger of their own log
// through it with a "component" attribute added. fmesh logs its own run
// details (cycles, activation results, panic stacks, stop reasons) at
// slog.LevelDebug, so a handler at that level shows them.
func WithLogger(logger *slog.Logger) Option {
	return func(fm *FMesh) error {
		if logger == nil {
			return errors.New("logger cannot be nil")
		}
		fm.logger = logger.With("mesh", fm.name)
		return nil
	}
}
