// Package statestoretest checks that a statestore.Store keeps the parts of the
// contract a test can see: whole-scope loads, put and delete, separate scopes
// (also ones with separators in them), binary and empty values, no aliasing of
// caller buffers, and concurrent use. Atomicity under failure is the store's
// own to test. Every store runs it: Memory here, the stores in fmesh-hub and
// yours:
//
//	func TestRedisStore(t *testing.T) {
//		statestoretest.Run(t, func(t *testing.T) statestore.Store { return newTestStore(t) })
//	}
package statestoretest

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/hovsep/fmesh/statestore"
)

// Run runs the conformance suite. newStore must return an empty store each
// time it is called.
func Run(t *testing.T, newStore func(t *testing.T) statestore.Store) {
	t.Helper()

	t.Run("unknown scope loads empty", func(t *testing.T) {
		got := mustLoad(t, newStore(t), "never/saved")
		if len(got) != 0 {
			t.Fatalf("Load of an unknown scope = %v, want empty", got)
		}
	})

	t.Run("save then load", func(t *testing.T) {
		s := newStore(t)
		mustSave(t, s, "m/a", map[string][]byte{"x": []byte("1"), "y": []byte("2")}, nil)
		mustSave(t, s, "m/a", map[string][]byte{"y": []byte("3")}, []string{"x"})
		want(t, mustLoad(t, s, "m/a"), map[string][]byte{"y": []byte("3")})
	})

	t.Run("scopes are separate", func(t *testing.T) {
		s := newStore(t)
		mustSave(t, s, "m/a", map[string][]byte{"k": []byte("a")}, nil)
		mustSave(t, s, "m/b", map[string][]byte{"k": []byte("b")}, nil)
		mustSave(t, s, "other/a", map[string][]byte{"k": []byte("c")}, nil)
		want(t, mustLoad(t, s, "m/a"), map[string][]byte{"k": []byte("a")})
		want(t, mustLoad(t, s, "m/b"), map[string][]byte{"k": []byte("b")})
		want(t, mustLoad(t, s, "other/a"), map[string][]byte{"k": []byte("c")})
	})

	t.Run("deleting every key empties the scope", func(t *testing.T) {
		s := newStore(t)
		mustSave(t, s, "m/a", map[string][]byte{"k": []byte("v")}, nil)
		mustSave(t, s, "m/a", nil, []string{"k", "missing"})
		want(t, mustLoad(t, s, "m/a"), map[string][]byte{})
	})

	t.Run("binary values round trip", func(t *testing.T) {
		s := newStore(t)
		v := []byte{0, 1, 2, 0xff, '\n', '"'}
		mustSave(t, s, "m/a", map[string][]byte{"bin": v}, nil)
		want(t, mustLoad(t, s, "m/a"), map[string][]byte{"bin": v})
	})

	t.Run("caller buffers are not retained", func(t *testing.T) {
		s := newStore(t)
		buf := []byte("before")
		mustSave(t, s, "m/a", map[string][]byte{"k": buf}, nil)
		copy(buf, "AFTER!")
		got := mustLoad(t, s, "m/a")
		want(t, got, map[string][]byte{"k": []byte("before")})
		got["k"][0] = 'X'
		want(t, mustLoad(t, s, "m/a"), map[string][]byte{"k": []byte("before")})
	})

	t.Run("scopes with separators stay apart", func(t *testing.T) {
		s := newStore(t)
		scopes := []string{"a/b", "a%2Fb", "a:b", "a/../b", `a\b`, "a b", "a.b"}
		for _, scope := range scopes {
			mustSave(t, s, scope, map[string][]byte{"k": []byte(scope)}, nil)
		}
		for _, scope := range scopes {
			want(t, mustLoad(t, s, scope), map[string][]byte{"k": []byte(scope)})
		}
	})

	t.Run("save leaves its arguments alone", func(t *testing.T) {
		s := newStore(t)
		put := map[string][]byte{"k": []byte("v")}
		del := []string{"x"}
		mustSave(t, s, "m/a", put, del)
		want(t, put, map[string][]byte{"k": []byte("v")})
		if len(del) != 1 || del[0] != "x" {
			t.Fatalf("Save changed del to %v", del)
		}
	})

	t.Run("empty value round trips", func(t *testing.T) {
		s := newStore(t)
		mustSave(t, s, "m/a", map[string][]byte{"empty": {}}, nil)
		got := mustLoad(t, s, "m/a")
		if v, ok := got["empty"]; !ok || len(v) != 0 {
			t.Fatalf("empty value came back as %q (present %v)", v, ok)
		}
	})

	runConcurrent(t, newStore)
}

// runConcurrent covers concurrent use: components commit from parallel
// activations.
func runConcurrent(t *testing.T, newStore func(t *testing.T) statestore.Store) {
	t.Helper()
	ctx := context.Background()

	t.Run("loads alongside saves on one scope", func(t *testing.T) {
		s := newStore(t)
		var wg sync.WaitGroup
		for i := range 16 {
			wg.Go(func() {
				key := fmt.Sprintf("k%d", i)
				if err := s.Save(ctx, "m/shared", map[string][]byte{key: []byte(key)}, nil); err != nil {
					t.Error(err)
				}
				if _, err := s.Load(ctx, "m/shared"); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if got := len(mustLoad(t, s, "m/shared")); got != 16 {
			t.Fatalf("stored %d keys, want 16", got)
		}
	})

	t.Run("concurrent saves to many scopes", func(t *testing.T) {
		s := newStore(t)
		var wg sync.WaitGroup
		errs := make(chan error, 32)
		for i := range 32 {
			wg.Go(func() {
				scope := fmt.Sprintf("m/c%d", i%8)
				key := fmt.Sprintf("k%d", i)
				if err := s.Save(ctx, scope, map[string][]byte{key: []byte(key)}, nil); err != nil {
					errs <- err
				}
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		total := 0
		for i := range 8 {
			total += len(mustLoad(t, s, fmt.Sprintf("m/c%d", i)))
		}
		if total != 32 {
			t.Fatalf("stored %d keys over 8 scopes, want 32", total)
		}
	})
}

func mustLoad(t *testing.T, s statestore.Store, scope string) map[string][]byte {
	t.Helper()
	got, err := s.Load(context.Background(), scope)
	if err != nil {
		t.Fatalf("Load(%q): %v", scope, err)
	}
	return got
}

func mustSave(t *testing.T, s statestore.Store, scope string, put map[string][]byte, del []string) {
	t.Helper()
	if err := s.Save(context.Background(), scope, put, del); err != nil {
		t.Fatalf("Save(%q): %v", scope, err)
	}
}

func want(t *testing.T, got, expected map[string][]byte) {
	t.Helper()
	if len(got) != len(expected) {
		t.Fatalf("got %d keys %v, want %v", len(got), got, expected)
	}
	for k, v := range expected {
		if !bytes.Equal(got[k], v) {
			t.Fatalf("key %q = %q, want %q", k, got[k], v)
		}
	}
}
