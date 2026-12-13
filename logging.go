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

// WithLogger is an FMesh option that sets the mesh logger, adding the "mesh"
// attribute: pass a base logger, not another mesh's Logger(). Components without
// their own logger use it with a "component" attribute. Run details are logged
// at slog.LevelDebug.
func WithLogger(logger *slog.Logger) Option {
	return func(fm *FMesh) error {
		if logger == nil {
			return errors.New("logger cannot be nil")
		}
		fm.logger = logger.With("mesh", fm.name)
		return nil
	}
}
