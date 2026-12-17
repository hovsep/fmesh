// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Components
package main

import (
	"fmt"
	"log"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	c, err := component.New("c")
	if err != nil {
		log.Fatal(err)
	}
	s := c.State()

	s.Set("hits", 1)
	fmt.Println(s.Has("hits"), s.Get("hits"), s.Get("missing"), s.GetOrDefault("missing", "n/a"))

	_, err = s.GetTyped[string]("hits")
	fmt.Println(err)

	fmt.Println(s.SetIfAbsent("hits", 100), s.SetIfAbsent("misses", 0))

	s.Upsert("hits", func(old any) any { return old.(int) + 1 })  // old is nil if missing
	fmt.Println(s.Update("nope", func(old any) any { return 1 })) // only if the key exists
	fmt.Println(s.UpdateAndGet("hits", func(old any) any { return old.(int) * 10 }))

	s.Delete("misses")
	fmt.Println(s.All()) // a copy
	// docs:end body
}
