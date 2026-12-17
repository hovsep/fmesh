// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Pipes
package main

import (
	"errors"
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
	_ = out.PipeTo(in) // PipeTo does not deduplicate: two pipes
	fmt.Println(out.Pipes().Len())

	if err := out.Unpipe(in); err != nil { // removes one pipe, from both ends
		log.Fatal(err)
	}
	fmt.Println(out.Pipes().Len(), in.Pipes().Len())

	if err := out.UnpipeAll(in); err != nil { // removes every pipe between the two
		log.Fatal(err)
	}
	fmt.Println(out.HasPipes())

	err = out.Unpipe(in)
	fmt.Println(errors.Is(err, port.ErrNotPiped))
	// docs:end body
}
