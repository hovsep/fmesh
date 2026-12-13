package statestore_test

import (
	"context"
	"fmt"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/statestore"
)

// A counter whose State outlives its mesh: every new mesh on the same store
// continues counting.
func Example() {
	store := statestore.NewMemory()
	for range 3 {
		fm, _ := fmesh.New("app")
		c, _ := component.New("counter",
			component.WithInputs("in"),
			component.WithStateStore(store),
			component.WithInitialState(func(s component.State) { s.Set("n", 0) }),
			component.WithActivationFunc(func(_ context.Context, this *component.Component) error {
				n, err := this.State().GetTyped[int]("n")
				if err != nil {
					return err
				}
				this.State().Set("n", n+1)
				return nil
			}),
		)
		_ = fm.AddComponents(c)
		_ = c.InputByName("in").PutPayloads("tick")
		if _, err := fm.Run(context.Background()); err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(c.StateScope(), c.State().Get("n"))
	}
	// Output:
	// app/counter 1
	// app/counter 2
	// app/counter 3
}
