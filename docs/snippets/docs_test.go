// Package snippets holds the programs behind the wiki's Go snippets. These
// tests are what keeps every snippet working: each program must build, run and
// print its output.txt, and every page must show exactly what the programs
// hold. After changing a program, run `make docs` in the repository root.
package snippets

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hovsep/fmesh/docs/snippets/internal/docgen"
)

func load(t *testing.T) map[string]*docgen.Snippet {
	t.Helper()
	snippets, err := docgen.Load(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(snippets) == 0 {
		t.Fatal("no programs found")
	}
	return snippets
}

func TestWikiShowsThePrograms(t *testing.T) {
	stale, err := docgen.Wiki(filepath.Join("..", "wiki"), load(t), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Fatalf("pages out of date with their programs: %s\nrun `make docs` in the repository root",
			strings.Join(stale, ", "))
	}
}

func TestProgramsRun(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs every program")
	}
	results := docgen.RunLocal(context.Background(), ".", docgen.Sorted(load(t)), 30*time.Second)
	for _, r := range results {
		t.Run(r.Snippet.Name, func(t *testing.T) {
			if r.Err != nil {
				t.Fatal(r.Err)
			}
			if r.Snippet.Output != nil && r.Stdout != *r.Snippet.Output {
				t.Fatalf("output differs from output.txt (run `make docs-output` to accept it)\n--- got\n%s--- want\n%s",
					r.Stdout, *r.Snippet.Output)
			}
		})
	}
}
