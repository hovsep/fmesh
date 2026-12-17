// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Export
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/export"
	"github.com/hovsep/fmesh-hub/export/dot"
	"github.com/hovsep/fmesh-hub/export/mermaid"
	"github.com/hovsep/fmesh-hub/export/yaml"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	c, err := component.New("noop",
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error { return nil }),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(c); err != nil {
		log.Fatal(err)
	}
	format := "dot" // e.g. from a CLI flag

	// docs:start pick
	exporters := map[string]export.Exporter{
		"yaml":    yaml.New(),
		"mermaid": mermaid.New(),
		"dot":     dot.New(),
	}
	e, ok := exporters[format]
	if !ok {
		log.Fatalf("unknown format %q", format)
	}
	data, err := e.Export(fm)
	// docs:end pick
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.SplitN(strings.TrimSpace(string(data)), "\n", 2)[0])
	// docs:end body
}
