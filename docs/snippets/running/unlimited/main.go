// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
)

func main() {
	// docs:start body
	fm, err := fmesh.New("long-running",
		fmesh.WithUnlimitedCycles(),
		fmesh.WithUnlimitedTime(),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(fm.Name())
	// docs:end body
}
