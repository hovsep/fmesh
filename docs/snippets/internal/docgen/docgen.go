// Package docgen keeps the wiki's Go snippets in step with the programs in
// docs/snippets.
//
// Every Go block in docs/wiki is generated. A page marks where a snippet goes:
//
//	<!-- snippet: signals/basics#typed output -->
//	<!-- /snippet -->
//
// "signals/basics" is a program, docs/snippets/signals/basics/main.go. "#typed"
// picks the lines between `// docs:start typed` and `// docs:end typed` in it;
// without a region the whole program is shown. "output" adds what the program
// prints (its output.txt) in a collapsed block; "mermaid" shows that output as a
// Mermaid diagram instead, for programs that export a mesh. Everything between the two
// markers is rewritten from the program, with a link that opens the whole
// program in the Go Playground.
//
// Playground links are content addressed: the ID is a hash of the program, so it
// is known without asking the playground. The playground only serves an ID it was
// sent, which Share does; the wiki workflow calls it on every sync.
package docgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// PlaygroundURL is where snippets are shared and run.
	PlaygroundURL = "https://go.dev"
	// SourceURL is the base of the links to a snippet's program on GitHub.
	SourceURL = "https://github.com/hovsep/fmesh/blob/main/docs/snippets/"

	outputFile = "output.txt"
	mainFile   = "main.go"
)

// Snippet is one program in docs/snippets.
type Snippet struct {
	// Name is the program's directory relative to the snippets root, with
	// forward slashes: "quickstart/stats".
	Name string
	// Dir is the program's directory on disk.
	Dir string
	// Body is main.go without its region markers: what the playground runs.
	Body string
	// Regions maps a region name to its lines, dedented, tabs as four spaces.
	Regions map[string]string
	// Output is the expected standard output, or nil when output.txt is absent
	// (the program must still exit 0).
	Output *string
}

var markerLine = regexp.MustCompile(`^\s*// docs:(start|end) ([\w-]+)\s*$`)

// Load reads every program under root: each directory holding a main.go,
// except internal/ and cmd/.
func Load(root string) (map[string]*Snippet, error) {
	snippets := make(map[string]*Snippet)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(root, path)
			if rel == "internal" || rel == "cmd" || strings.HasPrefix(d.Name(), ".") && rel != "." {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != mainFile {
			return nil
		}
		dir := filepath.Dir(path)
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return err
		}
		s, err := parse(filepath.ToSlash(rel), dir)
		if err != nil {
			return err
		}
		snippets[s.Name] = s
		return nil
	})
	return snippets, err
}

func parse(name, dir string) (*Snippet, error) {
	src, err := os.ReadFile(filepath.Join(dir, mainFile))
	if err != nil {
		return nil, err
	}
	s := &Snippet{Name: name, Dir: dir, Regions: make(map[string]string)}

	var body []string
	open := make(map[string][]string)
	var order []string
	for i, line := range strings.Split(string(src), "\n") {
		m := markerLine.FindStringSubmatch(line)
		if m == nil {
			body = append(body, line)
			for region := range open {
				open[region] = append(open[region], line)
			}
			continue
		}
		kind, region := m[1], m[2]
		switch kind {
		case "start":
			if _, ok := open[region]; ok {
				return nil, fmt.Errorf("%s/main.go:%d: region %q started twice", name, i+1, region)
			}
			if _, ok := s.Regions[region]; ok {
				return nil, fmt.Errorf("%s/main.go:%d: region %q defined twice", name, i+1, region)
			}
			open[region] = []string{}
			order = append(order, region)
		case "end":
			lines, ok := open[region]
			if !ok {
				return nil, fmt.Errorf("%s/main.go:%d: region %q ends but never started", name, i+1, region)
			}
			delete(open, region)
			s.Regions[region] = dedent(lines)
		}
	}
	if len(open) > 0 {
		var names []string
		for r := range open {
			names = append(names, r)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("%s/main.go: region(s) never end: %s", name, strings.Join(names, ", "))
	}
	s.Body = strings.Join(body, "\n")

	if out, err := os.ReadFile(filepath.Join(dir, outputFile)); err == nil {
		text := string(out)
		s.Output = &text
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

// dedent removes the indentation every non-blank line shares and turns the
// remaining leading tabs into four spaces each, which reads better on GitHub
// than its eight-column tabs.
func dedent(lines []string) string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	common := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, "\t"))
		if common < 0 || n < common {
			common = n
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		l = l[common:]
		tabs := len(l) - len(strings.TrimLeft(l, "\t"))
		out[i] = strings.Repeat("    ", tabs) + l[tabs:]
	}
	return strings.Join(out, "\n")
}

// ID is the Go Playground's ID for a shared program: a salted SHA-256 of the
// body, as golang.org/x/playground computes it (internal/snippet).
func ID(body string) string {
	const salt = "Go playground salt\n"
	h := sha256.New()
	_, _ = io.WriteString(h, salt)
	_, _ = io.WriteString(h, body)
	sum := h.Sum(nil)
	b := make([]byte, base64.URLEncoding.EncodedLen(len(sum)))
	base64.URLEncoding.Encode(b, sum)
	hashLen := 11
	for hashLen <= len(b) && b[hashLen-1] == '_' {
		hashLen++
	}
	return string(b)[:hashLen]
}

// PlayLink is the URL that opens the snippet in the Go Playground.
func (s *Snippet) PlayLink() string {
	return PlaygroundURL + "/play/p/" + ID(s.Body)
}

// Output kinds for Render.
const (
	NoOutput      = ""
	TextOutput    = "output"
	MermaidOutput = "mermaid"
)

// Render is the Markdown that goes between a page's snippet markers. output is
// one of NoOutput, TextOutput and MermaidOutput.
func (s *Snippet) Render(region, output string) (string, error) {
	code := dedent(strings.Split(s.Body, "\n"))
	if region != "" {
		r, ok := s.Regions[region]
		if !ok {
			return "", fmt.Errorf("snippet %s has no region %q", s.Name, region)
		}
		code = r
	}

	var b strings.Builder
	b.WriteString("```go\n")
	b.WriteString(code)
	b.WriteString("\n```\n\n")
	fmt.Fprintf(&b, "<sup>[▶ Run in the Go Playground](%s) · [Source](%s%s/main.go)</sup>\n",
		s.PlayLink(), SourceURL, s.Name)

	if output == NoOutput {
		return b.String(), nil
	}
	if s.Output == nil {
		return "", fmt.Errorf("snippet %s: output requested but %s has no %s", s.Name, s.Name, outputFile)
	}
	text := strings.TrimRight(*s.Output, "\n")
	switch output {
	case TextOutput:
		b.WriteString("\n<details>\n<summary>Output</summary>\n\n```text\n" + text + "\n```\n\n</details>\n")
	case MermaidOutput:
		b.WriteString("\nThe program prints this diagram:\n\n```mermaid\n" + text + "\n```\n")
	default:
		return "", fmt.Errorf("snippet %s: unknown output kind %q", s.Name, output)
	}
	return b.String(), nil
}

var (
	snippetBlock = regexp.MustCompile(`(?s)(<!-- snippet: ([\w/-]+)(?:#([\w-]+))?((?: [a-z]+)*) -->\n)(.*?)(<!-- /snippet -->)`)
	goFence      = regexp.MustCompile("(?m)^\\s*```go\\s*$")
)

// Page rewrites one Markdown page. It returns the new content, the snippets it
// uses, and an error for an unknown snippet, region or flag, or for a Go block
// outside the markers.
func Page(name, content string, snippets map[string]*Snippet) (string, []string, error) {
	var errs []error
	var used []string
	out := snippetBlock.ReplaceAllStringFunc(content, func(block string) string {
		m := snippetBlock.FindStringSubmatch(block)
		open, snip, region, flags, end := m[1], m[2], m[3], strings.Fields(m[4]), m[6]
		s, ok := snippets[snip]
		if !ok {
			errs = append(errs, fmt.Errorf("%s: unknown snippet %q", name, snip))
			return block
		}
		output := NoOutput
		for _, f := range flags {
			switch f {
			case TextOutput, MermaidOutput:
				output = f
			default:
				errs = append(errs, fmt.Errorf("%s: snippet %s: unknown flag %q", name, snip, f))
				return block
			}
		}
		rendered, err := s.Render(region, output)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			return block
		}
		used = append(used, snip)
		return open + rendered + end
	})

	// Every Go block must come from a program, so every one compiles and runs.
	stripped := snippetBlock.ReplaceAllString(out, "")
	if loc := goFence.FindStringIndex(stripped); loc != nil {
		line := 1 + strings.Count(stripped[:loc[0]], "\n")
		errs = append(errs, fmt.Errorf("%s: a ```go block outside snippet markers (near line %d of the page without its snippets): put the code in a program under docs/snippets", name, line))
	}
	return out, used, errors.Join(errs...)
}

// Wiki rewrites every page in dir. With write false it changes nothing and
// returns the pages that are out of date. Snippets no page uses are an error:
// each program exists to be shown.
func Wiki(dir string, snippets map[string]*Snippet, write bool) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)

	var stale []string
	var errs []error
	used := make(map[string]bool)
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		out, names, err := Page(filepath.Base(file), string(content), snippets)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, n := range names {
			used[n] = true
		}
		if bytes.Equal(content, []byte(out)) {
			continue
		}
		stale = append(stale, filepath.Base(file))
		if write {
			if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
				return nil, err
			}
		}
	}
	for name := range snippets {
		if !used[name] {
			errs = append(errs, fmt.Errorf("snippet %s is not used by any page", name))
		}
	}
	return stale, errors.Join(errs...)
}

// Sorted returns the snippets in name order.
func Sorted(snippets map[string]*Snippet) []*Snippet {
	out := make([]*Snippet, 0, len(snippets))
	for _, s := range snippets {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
