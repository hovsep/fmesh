package docgen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Result is what one program did when run.
type Result struct {
	Snippet *Snippet
	Stdout  string
	Err     error
}

// RunLocal builds and runs every program, at most GOMAXPROCS at a time. Each
// gets timeout to finish.
func RunLocal(ctx context.Context, moduleDir string, snippets []*Snippet, timeout time.Duration) []Result {
	bin, err := os.MkdirTemp("", "fmesh-snippets-")
	if err != nil {
		return []Result{{Err: err}}
	}
	defer os.RemoveAll(bin)

	results := make([]Result, len(snippets))
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for i, s := range snippets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = runOne(ctx, moduleDir, bin, s, timeout)
		}()
	}
	wg.Wait()
	return results
}

func runOne(ctx context.Context, moduleDir, bin string, s *Snippet, timeout time.Duration) Result {
	exe := filepath.Join(bin, strings.ReplaceAll(s.Name, "/", "_"))
	build := exec.CommandContext(ctx, "go", "build", "-o", exe, "./"+s.Name)
	build.Dir = moduleDir
	if out, err := build.CombinedOutput(); err != nil {
		return Result{Snippet: s, Err: fmt.Errorf("build: %w\n%s", err, out)}
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = s.Dir
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return Result{Snippet: s, Stdout: stdout.String(), Err: fmt.Errorf("run: %w\n%s", err, stderr.String())}
	}
	return Result{Snippet: s, Stdout: stdout.String()}
}

// Share sends a program to the Go Playground and checks that the playground
// gives it the ID the wiki links to.
func Share(ctx context.Context, client *http.Client, s *Snippet) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, PlaygroundURL+"/_/share", strings.NewReader(s.Body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("share %s: %s: %s", s.Name, resp.Status, bytes.TrimSpace(body))
	}
	if got, want := strings.TrimSpace(string(body)), ID(s.Body); got != want {
		return fmt.Errorf("share %s: playground returned ID %s, the wiki links to %s", s.Name, got, want)
	}
	return nil
}

// RunPlayground runs a program on the Go Playground, which builds it against
// the latest released fmesh and fmesh-hub modules, and returns its stdout.
func RunPlayground(ctx context.Context, client *http.Client, s *Snippet) (string, error) {
	form := url.Values{"version": {"2"}, "body": {s.Body}, "withVet": {"true"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, PlaygroundURL+"/_/compile", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("compile %s: %s: %s", s.Name, resp.Status, bytes.TrimSpace(b))
	}
	var out struct {
		Errors    string
		VetErrors string
		Status    int
		Events    []struct {
			Message string
			Kind    string
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("compile %s: %w", s.Name, err)
	}
	if out.Errors != "" {
		return "", fmt.Errorf("compile %s: %s", s.Name, out.Errors)
	}
	if out.VetErrors != "" {
		return "", fmt.Errorf("vet %s: %s", s.Name, out.VetErrors)
	}
	var stdout strings.Builder
	for _, e := range out.Events {
		if e.Kind == "stdout" {
			stdout.WriteString(e.Message)
		}
	}
	if out.Status != 0 {
		return stdout.String(), fmt.Errorf("run %s: exit status %d", s.Name, out.Status)
	}
	return stdout.String(), nil
}
