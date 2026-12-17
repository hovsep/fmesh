// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/meta"
)

// docs:start decl
type Celsius float64

// docs:end decl

func main() {
	// docs:start body
	m := meta.New()

	m.Set("count", 3)            // stored as int
	m.Set("ratio", float32(0.5)) // stored as float32
	m.Set("temp", Celsius(36.6)) // stored as Celsius

	// Numbers are not converted: an entry reads back only as the type it was written with.
	fmt.Println(m.Value[int]("count"))
	fmt.Println(m.Value[int64]("count"))
	fmt.Println(m.ValueOrDefault("count", 0))   // the entry
	fmt.Println(m.ValueOrDefault("count", 0.0)) // the default: the entry is an int

	// Your own types read as themselves.
	fmt.Println(m.Value[Celsius]("temp"))
	fmt.Println(m.Value[float64]("temp"))
	// docs:end body
}
