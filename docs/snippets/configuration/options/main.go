// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Configuration
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/hovsep/fmesh"
)

func main() {
	// docs:start body
	fm, err := fmesh.New("etl",
		fmesh.WithDescription("ETL pipeline"),
		fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll),
		fmesh.WithCyclesLimit(100),
		fmesh.WithTimeLimit(30*time.Second),
		fmesh.WithMaxConcurrency(8),
		fmesh.WithMeta("env", "production"),
		fmesh.WithMeta("version", 2.0),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(fm.Name(), "-", fm.Description())

	// Metadata mutates in place, like on components and ports.
	fm.Meta().Set("priority", 1)
	fmt.Println(fm.Meta().All())

	// Limits must be positive: use the Unlimited or Without option instead of 0.
	_, err = fmesh.New("bad", fmesh.WithCyclesLimit(0))
	fmt.Println(err)
	// docs:end body
}
