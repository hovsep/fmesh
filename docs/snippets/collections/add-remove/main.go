// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Collections-and-groups
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

// docs:start decl
func noop(context.Context, *component.Component) error { return nil }

// docs:end decl

func main() {
	// docs:start body
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	var cs []*component.Component
	for _, name := range []string{"old", "deprecated", "current"} {
		c, err := component.New(name, component.WithActivationFunc(noop))
		if err != nil {
			log.Fatal(err)
		}
		cs = append(cs, c)
	}

	if err := fm.AddComponents(cs...); err != nil { // add in bulk: one call
		log.Fatal(err)
	}
	err = fm.AddComponents(cs[2]) // names are unique: an error
	fmt.Println(err)

	if err := fm.RemoveComponents("old", "deprecated"); err != nil {
		log.Fatal(err)
	}
	fmt.Println(fm.Components().Len(), cs[0].MeshName() == "")
	// docs:end body
}
