// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Error-handling
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	parser, err := component.New("parser",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			fields := []string{"a", "b"}
			_ = fields[this.InputByName("in").Signals().Len()+2] // index out of range
			return nil
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fm, err := fmesh.New("mesh")
	if err != nil {
		log.Fatal(err)
	}
	if err := fm.AddComponents(parser); err != nil {
		log.Fatal(err)
	}
	_ = parser.InputByName("in").PutPayloads("x")

	_, err = fm.Run(context.Background()) // the panic is recovered: the process survives
	fmt.Println(err)

	// docs:start as
	var panicErr *component.PanicError
	if errors.As(err, &panicErr) {
		fmt.Println(panicErr.ComponentName, "panicked with:", panicErr.Value)
		fmt.Println("stack trace kept:", len(panicErr.StackTrace()) > 0)
	}
	// docs:end as
	// docs:end body
}
