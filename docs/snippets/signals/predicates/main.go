// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Signals
package main

import (
	"fmt"

	"github.com/hovsep/fmesh/signal"
)

func main() {
	// docs:start body
	signals := signal.NewGroup().
		With(signal.New("a").WithMeta("priority", "high").WithMeta("source", "sensor1")).
		With(signal.New("b").WithMeta("priority", "low").WithMeta("source", "sensor2")).
		With(signal.New("c").WithMeta("source", "gateway"))

	urgent := signals.Filter(signal.And(
		signal.HasMeta("priority"),
		signal.MetaEquals("priority", "high"),
	))
	fromSensors := signals.Filter(signal.Or(
		signal.MetaEquals("source", "sensor1"),
		signal.MetaEquals("source", "sensor2"),
	))
	untagged := signals.Filter(signal.Not(signal.HasAnyMeta("priority")))
	fmt.Println(urgent.Len(), fromSensors.Len(), untagged.Len())

	fmt.Println(signals.Count(signal.MetaContains("source", "sensor")))
	fmt.Println(signals.Any(signal.MetaEquals("priority", "low")))
	fmt.Println(signals.Every(signal.HasMeta("source")))
	// docs:end body
}
