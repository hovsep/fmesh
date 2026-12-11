package fmesh_test

import (
	"context"
	"fmt"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/signal"
)

// ExampleWithInbox feeds a running mesh from another goroutine. The mesh waits
// on the inbox while idle and stops once the inbox is closed.
func ExampleWithInbox() {
	inbox := make(chan fmesh.Inbound)

	fm, err := fmesh.New("greeter", fmesh.WithInbox(inbox), fmesh.WithUnlimitedTime())
	if err != nil {
		panic(err)
	}
	greet, err := component.New("greet",
		component.WithInputs("name"),
		component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
			for name := range this.InputByName("name").Signals().Payloads() {
				fmt.Printf("hello, %s\n", name)
			}
			return nil
		}))
	if err != nil {
		panic(err)
	}
	if err := fm.AddComponents(greet); err != nil {
		panic(err)
	}

	go func() {
		defer close(inbox)
		for _, name := range []string{"Ann", "Bob"} {
			inbox <- fmesh.Inbound{Component: "greet", Port: "name", Signals: signal.NewGroup(name)}
		}
	}()

	if _, err := fm.Run(context.Background()); err != nil {
		panic(err)
	}
	// Output:
	// hello, Ann
	// hello, Bob
}
