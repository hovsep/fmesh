// Command docgen regenerates the wiki's Go snippets from the programs in
// docs/snippets, and talks to the Go Playground for the wiki workflow.
//
//	go run ./cmd/docgen                 # rewrite docs/wiki from the programs
//	go run ./cmd/docgen -update-output  # also rerun programs and rewrite their output.txt
//	go run ./cmd/docgen -share          # register every program on the playground
//	go run ./cmd/docgen -playground     # run every program on the playground, compare output
//
// Run it from docs/snippets. `make docs` in the repository root does the first.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/hovsep/fmesh/docs/snippets/internal/docgen"
)

func main() {
	updateOutput := flag.Bool("update-output", false, "run every program that has an output.txt and rewrite it")
	share := flag.Bool("share", false, "share every program on the Go Playground")
	playground := flag.Bool("playground", false, "run every program on the Go Playground and compare its output")
	flag.Parse()

	if err := run(*updateOutput, *share, *playground); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(updateOutput, share, playground bool) error {
	ctx := context.Background()
	snippets, err := docgen.Load(".")
	if err != nil {
		return err
	}
	sorted := docgen.Sorted(snippets)

	switch {
	case share:
		client := &http.Client{Timeout: 30 * time.Second}
		var errs []error
		for _, s := range sorted {
			if err := docgen.Share(ctx, client, s); err != nil {
				errs = append(errs, err)
				continue
			}
			fmt.Println("shared", s.Name, s.PlayLink())
		}
		return errors.Join(errs...)

	case playground:
		client := &http.Client{Timeout: 60 * time.Second}
		var errs []error
		for _, s := range sorted {
			out, err := docgen.RunPlayground(ctx, client, s)
			switch {
			case err != nil:
				errs = append(errs, err)
			case s.Output != nil && out != *s.Output:
				errs = append(errs, fmt.Errorf("%s: playground output differs from output.txt:\n--- playground\n%s--- output.txt\n%s", s.Name, out, *s.Output))
			default:
				fmt.Println("ok", s.Name)
			}
		}
		return errors.Join(errs...)
	}

	if updateOutput {
		var errs []error
		for _, r := range docgen.RunLocal(ctx, ".", sorted, 30*time.Second) {
			if r.Err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", r.Snippet.Name, r.Err))
				continue
			}
			if r.Snippet.Output == nil {
				continue
			}
			if err := os.WriteFile(filepath.Join(r.Snippet.Dir, "output.txt"), []byte(r.Stdout), 0o644); err != nil {
				return err
			}
		}
		if err := errors.Join(errs...); err != nil {
			return err
		}
		if snippets, err = docgen.Load("."); err != nil {
			return err
		}
	}

	stale, err := docgen.Wiki(filepath.Join("..", "wiki"), snippets, true)
	for _, page := range stale {
		fmt.Println("updated", page)
	}
	return err
}
