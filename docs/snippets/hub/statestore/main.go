// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Ready-made-plugins
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh-hub/plugins/statestore"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
// newCounter builds the same component in every "process": same name, same store.
func newCounter(store statestore.Store) *component.Component {
	c, err := component.New("counter",
		component.WithInputs("in"),
		component.WithInitialState(func(s component.State) { s.Set("count", 0) }),
		statestore.WithStore(store), // stored values win over the initial state
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			this.State().Upsert("count", func(old any) any {
				return old.(int) + this.InputByName("in").Signals().Len()
			})
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

func run(store statestore.Store, events ...any) {
	fm, err := fmesh.New("app")
	if err != nil {
		log.Fatal(err)
	}
	c := newCounter(store)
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
	store := statestore.NewMemory()

	run(store, "a", "b") // a fresh mesh, a fresh component...
	run(store, "c")      // ...picks up where the last one stopped
	// docs:end body
}
