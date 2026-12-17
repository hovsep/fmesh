// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Metadata
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/meta"
)

func main() {
	// docs:start body
	m := meta.New()

	// Write (add or update). The type comes from the value.
	m.Set("env", "prod")
	m.Set("weight", 0.85)
	m.Set("retries", 3)
	m.Set("critical", true)
	m.SetMany(map[string]string{"region": "us-west", "tier": "backend"})
	m.SetMany(map[string]float64{"latency_ms": 42, "load": 0.7})

	// Read: name the type you expect.
	env, err := m.Value[string]("env") // an error if absent or not a string
	fmt.Println(env, err)
	n, err := m.Value[int]("retries")
	fmt.Println(n, err)

	// Read: the type comes from the default or the comparison value.
	fmt.Println(m.ValueOrDefault("region", "unknown"))
	fmt.Println(m.ValueOrDefault("zone", "unknown"))
	fmt.Println(m.ValueIs("env", "prod"), m.ValueIs("retries", 0))

	// Presence
	fmt.Println(m.Has("env"), m.Has("env", "weight"), m.HasAny("dev", "staging"))

	// Shape
	fmt.Println(m.Keys()) // sorted
	fmt.Println(m.Len(), m.IsEmpty())

	// Remove: missing keys are ignored.
	m.Remove("load", "tier", "nope")

	// New stores; the receiver does not change.
	clone := m.Clone()
	onlyStrings := m.Filter(func(key string, value any) bool {
		_, ok := value.(string)
		return ok
	})
	fmt.Println(clone.Len(), onlyStrings.Keys())

	// Write methods return the store, so they chain.
	m.Clear().Set("a", "1").Set("b", 2.0)
	fmt.Println(m.All())
	// docs:end body
}
