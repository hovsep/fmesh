// From the F-Mesh wiki: https://github.com/hovsep/fmesh/wiki/Error-handling
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/hovsep/fmesh/component"
)

func main() {
	// docs:start body
	var errTemporary = errors.New("temporary")

	calls := 0
	c, err := component.New("api",
		component.WithInputs("request"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			calls++
			if calls == 2 {
				return errors.New("permanent: bad request")
			}
			return fmt.Errorf("call %d: %w", calls, errTemporary)
		}),
		component.WithRetry(5), // still the maximum number of attempts
		component.WithRetryIf(func(ctx context.Context, attempt int, err error) bool {
			if !errors.Is(err, errTemporary) {
				return false // retry only temporary errors
			}
			select { // back off before the next attempt
			case <-time.After(time.Duration(attempt) * 10 * time.Millisecond):
				return true
			case <-ctx.Done():
				return false // do not wait past a canceled run
			}
		}),
	)
	if err != nil {
		log.Fatal(err)
	}
	_ = c.InputByName("request").PutPayloads("GET /")
	r := c.MaybeActivate(context.Background())
	fmt.Println(calls, r.Err())
	// docs:end body
}
