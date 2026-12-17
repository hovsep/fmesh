// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh/port"
	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	p, err := port.NewInput("in")
	if err != nil {
		log.Fatal(err)
	}
	if err := p.PutPayloads(7, 8, 9); err != nil {
		log.Fatal(err)
	}

	n, err := p.Signals().FirstAs[int]()      // signal.ErrNoSignalsInGroup when empty
	m := p.Signals().FirstPayloadOrDefault(0) // the default when empty or of another type
	fmt.Println(n, err, m)

	_, err = signal.NewGroup().FirstAs[int]()
	fmt.Println(err)
	// docs:end body
}
