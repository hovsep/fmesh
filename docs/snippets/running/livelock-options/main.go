// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Running-a-mesh
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
)

func main() {
	// docs:start body
	patient, err := fmesh.New("patient", fmesh.WithLivelockThreshold(5)) // 5 stalled cycles (default 2)
	if err != nil {
		log.Fatal(err)
	}
	unchecked, err := fmesh.New("unchecked", fmesh.WithoutLivelockDetection()) // never stop for this reason
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(patient.Name(), unchecked.Name())
	// docs:end body
}
