// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Caveats
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/port"
)

func main() {
	// docs:start body
	a, err := component.New("a", component.WithOutputs("out"))
	if err != nil {
		log.Fatal(err)
	}
	b, err := component.New("b", component.WithInputs("in"))
	if err != nil {
		log.Fatal(err)
	}
	out, in := a.OutputByName("out"), b.InputByName("in")

	_ = out.PipeTo(in)
	_ = out.PipeTo(in) // a second edge: every signal now arrives twice
	fmt.Println("pipes:", out.Pipes().Len())
	_ = out.UnpipeAll(in) // removes every pipe from out to in

	// docs:start check
	// Check first when the wiring code can run more than once.
	pipeOnce := func(out, in *port.Port) error {
		if out.Pipes().Any(func(p *port.Port) bool { return p == in }) {
			return nil
		}
		return out.PipeTo(in)
	}
	// docs:end check
	_ = pipeOnce(out, in)
	_ = pipeOnce(out, in)
	fmt.Println("pipes:", out.Pipes().Len())
	// docs:end body
}
