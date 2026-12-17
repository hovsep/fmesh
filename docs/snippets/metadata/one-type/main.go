// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/meta"
)

func main() {
	// docs:start body
	m := meta.New()
	m.Set("port", "8080")

	// A read with the wrong type is an error from Value,
	// and the same as a missing key for ValueOrDefault and ValueIs.
	_, err := m.Value[float64]("port")
	fmt.Println(err)
	fmt.Println(m.ValueOrDefault("port", 0.0))
	fmt.Println(m.ValueIs("port", 8080.0))

	// Writing another type replaces the entry.
	m.Set("port", 8080.0)
	fmt.Println(m.ValueIs("port", 8080.0))
	// docs:end body
}
