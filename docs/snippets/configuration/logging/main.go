// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Configuration
package main

import (
	"context"
	"log"
	"log/slog"
	"os"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
// noTime drops the time attribute, so the output is the same on every run.
func noTime(groups []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey && len(groups) == 0 {
		return slog.Attr{}
	}
	return a
}

// docs:end decl

func main() {
	// docs:start body
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level:       slog.LevelInfo, // LevelDebug also shows fmesh's own run details
		ReplaceAttr: noTime,
	}))

	fm, err := fmesh.New("orders", fmesh.WithLogger(logger))
	if err != nil {
		log.Fatal(err)
	}
	router, err := component.New("router",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			for p := range this.InputByName("in").Signals().Payloads() {
				this.Logger().InfoContext(ctx, "routing", "payload", p)
			}
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(router); err != nil { // the component now uses the mesh logger
		log.Fatal(err)
	}

	fm.Logger().Info("seeded", "orders", 2)
	_ = router.InputByName("in").PutPayloads("order#1", "order#2")
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// docs:end body
}
