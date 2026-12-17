// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/hovsep/fmesh"
	files "github.com/hovsep/fmesh-hub/plugins/statestore-files"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func run(dir string, events ...any) {
	fm, err := fmesh.New("app")
	if err != nil {
		log.Fatal(err)
	}
	c, err := component.New("counter",
		component.WithInputs("in"),
		files.WithStore(dir), // State in dir, one file per mesh/component
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			this.State().Upsert("count", func(old any) any {
				n, _ := old.(int)
				return n + this.InputByName("in").Signals().Len()
			})
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(c); err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("in").PutPayloads(events...)
	if _, err := fm.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	fmt.Println("count:", c.State().Get("count"))
}

// docs:end decl

func main() {
	// docs:start body
	dir, err := os.MkdirTemp("", "state")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)

	run(dir, "a", "b")
	run(dir, "c") // as if the process had restarted

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		fmt.Println(e.Name())
	}
	// docs:end body
}
