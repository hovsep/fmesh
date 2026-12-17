// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	group := signal.NewGroup(1, nil, 3, []int{4, 5, 6}, map[byte]byte{7: 8})
	fmt.Println(group.Len())

	// A signal can carry a whole group:
	batch := signal.New(signal.NewGroup("a", "b"))
	inner, err := batch.AsGroup()
	fmt.Println(inner.Len(), err)
	// docs:end body
}
