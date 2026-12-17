// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ports
package main

import (
	"fmt"
	"log"
	"slices"

	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	p, err := port.NewInput("in")
	if err != nil {
		log.Fatal(err)
	}
	if err := p.PutSignals(signal.New("data"), signal.New(42)); err != nil { // signals
		log.Fatal(err)
	}
	if err := p.PutPayloads("more", 43); err != nil { // raw payloads
		log.Fatal(err)
	}
	if err := p.PutSignalGroups(signal.NewGroup(1, 2), signal.NewGroup(3)); err != nil { // whole groups
		log.Fatal(err)
	}
	fmt.Println(slices.Collect(p.Signals().Payloads()))
	// docs:end body
}
