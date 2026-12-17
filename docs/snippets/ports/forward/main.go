// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

// docs:start decl
func newPort(name string, payloads ...any) *port.Port {
	p, err := port.NewOutput(name)
	if err != nil {
		log.Fatal(err)
	}
	if err := p.PutPayloads(payloads...); err != nil {
		log.Fatal(err)
	}
	return p
}

// docs:end decl

func main() {
	// docs:start body
	ctx := context.Background()
	source := newPort("source")
	_ = source.PutSignals(
		signal.New("alpha").WithMeta("type", "data"),
		signal.New("beta").WithMeta("type", "control"),
	)

	// Copy all signals
	all := newPort("all")
	if err := port.ForwardSignals(ctx, source, all); err != nil {
		log.Fatal(err)
	}

	// Copy only matching signals
	data := newPort("data")
	if err := port.ForwardWithFilter(ctx, source, data, signal.MetaEquals("type", "data")); err != nil {
		log.Fatal(err)
	}

	// Transform, then copy
	upper := newPort("upper")
	if err := port.ForwardWithMap(ctx, source, upper, func(s *signal.Signal) *signal.Signal {
		return s.MapPayload(func(p any) any { return strings.ToUpper(p.(string)) })
	}); err != nil {
		log.Fatal(err)
	}

	for _, p := range []*port.Port{source, all, data, upper} {
		fmt.Println(p.Name(), slices.Collect(p.Signals().Payloads()))
	}
	// docs:end body
}
