# Downstream consumers

F-Mesh is a library, and its callers live outside this repo. **"No caller in this repo" is not
evidence that a public symbol is unused.** Two sibling repos use the public API:

| Repo | Contents |
|---|---|
| [`hovsep/fmesh-examples`](https://github.com/hovsep/fmesh-examples) | Every documented example. One Go module (`basics/`, `patterns/`, `simulation/`, `graphics/`, `web/`, `internal/`) that imports the hub's `export/dot` and `plugins/autowire`. `e2e/` is a separate browser-test module that does not import fmesh. |
| [`hovsep/fmesh-hub`](https://github.com/hovsep/fmesh-hub) | Extensions, one Go module per directory: `export` (the exporters of wiki `701.-Export`: `json`, `yaml`, `dot`, `mermaid`, `d2`, `plantuml`, `three`), `plugins/autowire`, `plugins/cron`, `plugins/feed`, `plugins/profiler`, `plugins/statestore`, `plugins/statestore-files`, `plugins/typecheck`, `tools/debugger`, `tools/expr2mesh`. Each pins fmesh in its own `go.mod` (a release or a pseudo-version of a `main` commit). |

## Before deleting any exported symbol

Static analysis of this repo cannot see these callers:
- `gopls references` may show a method used only by its own unit test while downstream depends on it.
- Grepping the sibling repos for `package.Symbol` is **not** enough. It finds
  `component.WithIndexedInputs` but misses method calls like `.Find(...)`, which are most of
  what deletions remove.

**The only reliable check is to compile them** (next section).

Why: one cleanup removed 107 exported symbols with no in-repo caller; six were used downstream
and had to be restored. Two hints predict this better than reference counts:
- **Symmetry.** When only one half of a pair (`WithX`/`WithY`, `X()`/`Y()`) looks unused, the other
  half is almost always used somewhere you cannot see.
- **Coherent feature sets.** Removing part of a documented group (the metadata tiers in
  `design.md`, the predicate combinators, the typed accessors) leaves a worse API than removing
  all of it or none.

## Compile-checking downstream

Run this before proposing any public API removal, and again before finishing. CI runs the same
check on every pull request and push to `main` (the `downstream` job in `.github/workflows/ci.yml`,
not a required check).

The repos are checked out next to this one (`../fmesh-hub`, `../fmesh-examples`); clone them if
not. A `go.work` in their parent directory makes every module build against the working copies
instead of the released versions its `go.mod` pins. It belongs to no repo and is never committed.
No `replace` is needed.

```bash
# Once, in the directory that holds the checkouts
cd ..
go work init ./fmesh
go work use -r ./fmesh-hub      # every hub module
go work use ./fmesh-examples

# The check. `work` means every package of every module in the workspace.
export GOWORK=$PWD/go.work      # fmesh-hub has its own go.work, which would win inside it
go build -gcflags=-e work && go vet work
```

After adding a hub module, run `go work use -r ./fmesh-hub` again.

The workspace needs every version a `go.mod` requires to exist, even for modules it replaces
with a working copy. So bump a `require` only to a tag or a commit that is already pushed.

Do not skip these three:

1. **`-gcflags=-e`** — without it the compiler stops at "too many errors" per package and the list
   is silently cut short.
2. **`go vet`, not only `go build`.** `go build ./...` skips `_test.go`, and much downstream API
   use is in tests (e.g. `simulation/life/*_test.go`). `go vet` type-checks tests without running
   them (`make test` there takes ~15 minutes).
3. **Diff against `main`.** The downstream repos may already be broken against `main`. Build
   against a `main` worktree and against your branch, then compare:

```bash
git -C fmesh worktree add -q --detach /tmp/base main
for r in /tmp/base ./fmesh; do
  go work edit -dropuse ./fmesh -dropuse /tmp/base && go work use $r
  go build -gcflags=-e work 2>&1 \
    | grep -oE "has no field or method [A-Za-z]+|undefined: [a-z]+\.[A-Za-z]+" | sort -u > /tmp/e.$(basename $r)
done
comm -13 /tmp/e.base /tmp/e.fmesh   # errors only your branch introduces
```

## When a removal is still right

Breaking these repos is sometimes correct, but it is the user's decision, not a detail to absorb
into a cleanup. Report the exact symbol list and who calls each one. Say where the replacement is
truly better — e.g. `Components().All()` once returned a map, so iterating it was
non-deterministic; the name-ordered iterator that replaced it is better for anything that
renders output.
