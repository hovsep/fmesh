// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Tools
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/hovsep/fmesh-hub/tools/expr2mesh"
)

func main() {
	// docs:start body
	ctx := context.Background()

	e, err := expr2mesh.Build(`(a + b) * max(a, c) > 10 ? "high" : "low"`)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("inputs:", e.Inputs())
	fmt.Println("depth:", e.Depth()) // cycles until the root has its value

	for _, env := range []map[string]any{
		{"a": 1, "b": 2, "c": 9},
		{"a": 1, "b": 1, "c": 1},
	} {
		v, err := e.Eval(ctx, env)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(env, "=>", v)
	}

	// The mesh is a plain *fmesh.FMesh: export it, profile it, step through it.
	fmt.Println("components:", e.Mesh().Components().Len())

	// A failure inside a component travels on as a value and names the subexpression.
	div, err := expr2mesh.Build(`a % b`)
	if err != nil {
		log.Fatal(err)
	}
	_, err = div.Eval(ctx, map[string]any{"a": 1, "b": 0})
	fmt.Println(strings.SplitN(err.Error(), "\n", 2)[0])
	// docs:end body
}
