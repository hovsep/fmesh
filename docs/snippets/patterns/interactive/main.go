// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Patterns-and-recipes
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/cycle"
)

func main() {
	// docs:start body
	echo, err := component.New("echo",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			fmt.Println("echo:", this.InputByName("in").Signals().FirstPayloadOrNil())
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("repl")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(echo); err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// docs:start owner
	commands := make(chan func(fm *fmesh.FMesh))

	go func() { // any other goroutine sends work, never touches the mesh
		commands <- func(fm *fmesh.FMesh) {
			_ = fm.ComponentByName("echo").InputByName("in").PutPayloads("hello")
		}
		commands <- func(fm *fmesh.FMesh) {} // a command that puts nothing
		close(commands)
	}()

	// The owner: the only goroutine that puts signals, runs and reads.
	for cmd := range commands {
		cmd(fm)
		ri, err := fm.Run(ctx) // advance one step
		if err != nil {
			log.Fatal(err)
		}
		if ri.Cycles.Count(func(c *cycle.Cycle) bool { return c.HasActivatedComponents() }) == 0 {
			fmt.Println("idle step: wait for the next command")
		}
	}
	// docs:end owner
	// docs:end body
}
