package statestore

import (
	"context"
	"maps"
	"slices"
	"sync"
)

// Memory is a Store that keeps everything in a map. It lives as long as the
// process, so it suits tests and meshes rebuilt within one process.
type Memory struct {
	mu     sync.Mutex
	scopes map[string]map[string][]byte
}

// Memory is a Store.
var _ Store = (*Memory)(nil)

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory {
	return &Memory{scopes: make(map[string]map[string][]byte)}
}

// Load implements Store.
func (m *Memory) Load(_ context.Context, scope string) (map[string][]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string][]byte, len(m.scopes[scope]))
	for k, v := range m.scopes[scope] {
		out[k] = slices.Clone(v)
	}
	return out, nil
}

// Save implements Store.
func (m *Memory) Save(_ context.Context, scope string, put map[string][]byte, del []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored := m.scopes[scope]
	if stored == nil {
		stored = make(map[string][]byte, len(put))
		m.scopes[scope] = stored
	}
	for k, v := range put {
		stored[k] = slices.Clone(v)
	}
	for _, k := range del {
		delete(stored, k)
	}
	if len(stored) == 0 {
		delete(m.scopes, scope)
	}
	return nil
}

// Scopes returns the scopes that hold at least one key, sorted.
func (m *Memory) Scopes() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Sorted(maps.Keys(m.scopes))
}
