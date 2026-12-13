package component

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComponent_WithInitialState(t *testing.T) {
	tests := []struct {
		name      string
		component *Component
		wantState State
	}{
		{
			name:      "no initial state",
			component: mustNew("c1"),
			wantState: newState(),
		},
		{
			name: "with initial state",
			component: mustNew("c1", WithInitialState(func(state State) {
				state.Set("battery", 100.00)
				state.Set("speed", 200)
				state.Set("data", []byte{1, 2, 3})
				state.Set("secret", "LEON")
			})),
			wantState: State{backend: volatileBackend{}, volatile: map[string]any{
				"battery": 100.00,
				"speed":   200,
				"data":    []byte{1, 2, 3},
				"secret":  "LEON",
			}},
		},
		{
			name:      "with nil state initializer",
			component: mustNew("c1", WithInitialState(nil)),
			wantState: newState(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantState, tt.component.State())
		})
	}
}

func TestComponent_ResetState(t *testing.T) {
	tests := []struct {
		name       string
		initState  func(State)
		assertions func(t *testing.T, c *Component)
	}{
		{
			name: "empty state remains empty",
			initState: func(s State) {
				// do nothing
			},
			assertions: func(t *testing.T, c *Component) {
				c.ResetState()
				assert.Empty(t, c.State().volatile, "state should remain empty after reset")
			},
		},
		{
			name: "state with keys is cleared",
			initState: func(s State) {
				s.Set("a", 1)
				s.Set("b", "text")
				s.Set("c", []int{1, 2, 3})
			},
			assertions: func(t *testing.T, c *Component) {
				c.ResetState()
				assert.Empty(t, c.State().volatile, "state should be empty after reset")
			},
		},
		{
			name: "state can be reused after reset",
			initState: func(s State) {
				s.Set("key", "value")
			},
			assertions: func(t *testing.T, c *Component) {
				c.ResetState()
				assert.Empty(t, c.State().volatile, "state should be empty after reset")
				c.State().Set("new", 123)
				assert.Equal(t, 123, c.State().Get("new"))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := mustNew("comp", WithInitialState(tt.initState))
			if tt.assertions != nil {
				tt.assertions(t, c)
			}
		})
	}
}

func TestState_Has(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		want      bool
	}{
		{
			name:      "key absent",
			initState: func(s State) {},
			key:       "name",
			want:      false,
		},
		{
			name: "key present",
			initState: func(s State) {
				s.Set("name", "Leon")
			},
			key:  "name",
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)
			assert.Equal(t, tt.want, s.Has(tt.key))
		})
	}
}

func TestState_Get(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		want      any
	}{
		{
			name:      "key absent",
			initState: func(s State) {},
			key:       "name",
			want:      nil,
		},
		{
			name: "key present",
			initState: func(s State) {
				s.Set("name", "Leon")
			},
			key:  "name",
			want: "Leon",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)
			assert.Equal(t, tt.want, s.Get(tt.key))
		})
	}
}

func TestState_GetOrDefault(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		defVal    any
		want      any
	}{
		{
			name:      "key absent",
			initState: func(s State) {},
			key:       "name",
			defVal:    "Vita",
			want:      "Vita",
		},
		{
			name: "key present",
			initState: func(s State) {
				s.Set("name", "Leon")
			},
			key:    "name",
			defVal: "Vita",
			want:   "Leon",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)
			assert.Equal(t, tt.want, s.GetOrDefault(tt.key, tt.defVal))
		})
	}
}

func TestState_All(t *testing.T) {
	t.Run("empty state yields nothing", func(t *testing.T) {
		for k := range newState().All() {
			t.Fatalf("unexpected key %q", k)
		}
	})

	t.Run("yields every key in key order", func(t *testing.T) {
		s := newState()
		s.Set("b", 2)
		s.Set("c", "three")
		s.Set("a", 1)
		var keys []string
		var values []any
		for k, v := range s.All() {
			keys = append(keys, k)
			values = append(values, v)
		}
		assert.Equal(t, []string{"a", "b", "c"}, keys)
		assert.Equal(t, []any{1, 2, "three"}, values)
	})

	t.Run("stops when the loop breaks", func(t *testing.T) {
		s := newState()
		s.Set("a", 1)
		s.Set("b", 2)
		var keys []string
		for k := range s.All() {
			keys = append(keys, k)
			break
		}
		assert.Equal(t, []string{"a"}, keys)
	})

	t.Run("keys deleted during the loop are skipped", func(t *testing.T) {
		s := newState()
		s.Set("a", 1)
		s.Set("b", 2)
		var keys []string
		for k := range s.All() {
			keys = append(keys, k)
			s.Delete("b")
		}
		assert.Equal(t, []string{"a"}, keys)
	})
}

func TestState_Delete(t *testing.T) {
	tests := []struct {
		name       string
		initState  func(State)
		key        string
		wantExists bool
	}{
		{
			name:       "delete non-existent key",
			initState:  func(s State) {},
			key:        "missing",
			wantExists: false,
		},
		{
			name: "delete existing key",
			initState: func(s State) {
				s.Set("name", "Leon")
				s.Set("fruit", "banana")
			},
			key:        "name",
			wantExists: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)
			s.Delete(tt.key)
			assert.Equal(t, tt.wantExists, s.Has(tt.key))
		})
	}
}

func TestState_GetTyped(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		want      int
		wantErr   string
	}{
		{
			name:      "existing key of the asked-for type",
			initState: func(s State) { s.Set("num", 42) },
			key:       "num",
			want:      42,
		},
		{
			name:      "missing key",
			initState: func(State) {},
			key:       "missing",
			wantErr:   `state key "missing" not found`,
		},
		{
			name:      "wrong type",
			initState: func(s State) { s.Set("num", "forty-two") },
			key:       "num",
			wantErr:   `state key "num" is string, not int`,
		},
		{
			name:      "nil value is a wrong type, not a missing key",
			initState: func(s State) { s.Set("num", nil) },
			key:       "num",
			wantErr:   `state key "num" is <nil>, not int`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)

			got, err := s.GetTyped[int](tt.key)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.Zero(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestState_SetIfAbsent(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		value     any
		wantSet   bool
		wantVal   any
	}{
		{
			name:      "sets missing key",
			initState: func(s State) {},
			key:       "k",
			value:     100,
			wantSet:   true,
			wantVal:   100,
		},
		{
			name:      "does not overwrite existing",
			initState: func(s State) { s.Set("k", 50) },
			key:       "k",
			value:     100,
			wantSet:   false,
			wantVal:   50,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)
			got := s.SetIfAbsent(tt.key, tt.value)
			assert.Equal(t, tt.wantSet, got)
			assert.Equal(t, tt.wantVal, s.Get(tt.key))
		})
	}
}

func TestState_Upsert(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		fn        func(any) any
		want      any
	}{
		{
			name:      "upsert missing key",
			initState: func(s State) {},
			key:       "counter",
			fn: func(old any) any {
				if old == nil {
					return 1
				}
				return old.(int) + 1
			},
			want: 1,
		},
		{
			name:      "upsert existing key",
			initState: func(s State) { s.Set("counter", 5) },
			key:       "counter",
			fn: func(old any) any {
				if old == nil {
					return 1
				}
				return old.(int) + 1
			},
			want: 6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)
			s.Upsert(tt.key, tt.fn)
			assert.Equal(t, tt.want, s.Get(tt.key))
		})
	}
}

func TestState_Update(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		fn        func(any) any
		want      any
		wantBool  bool
	}{
		{
			name:      "update existing key",
			initState: func(s State) { s.Set("val", 10) },
			key:       "val",
			fn:        func(old any) any { return old.(int) + 5 },
			want:      15,
			wantBool:  true,
		},
		{
			name:      "update missing key",
			initState: func(s State) {},
			key:       "missing",
			fn:        func(old any) any { return 1 },
			want:      nil,
			wantBool:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)
			got := s.Update(tt.key, tt.fn)
			assert.Equal(t, tt.wantBool, got)
			if got {
				assert.Equal(t, tt.want, s.Get(tt.key))
			} else {
				assert.Nil(t, s.Get(tt.key))
			}
		})
	}
}

func TestState_UpdateAndGet(t *testing.T) {
	tests := []struct {
		name      string
		initState func(State)
		key       string
		fn        func(any) any
		want      any
	}{
		{
			name:      "returns the value it stored",
			initState: func(s State) { s.Set("val", 10) },
			key:       "val",
			fn:        func(old any) any { return old.(int) + 5 },
			want:      15,
		},
		{
			// Unlike Update, which reports a miss and changes nothing.
			name:      "creates a missing key and hands back the new value",
			initState: func(State) {},
			key:       "counter",
			fn: func(old any) any {
				if old == nil {
					return 1
				}
				return old.(int) + 1
			},
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			tt.initState(s)

			got := s.UpdateAndGet(tt.key, tt.fn)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want, s.Get(tt.key), "the returned value is the stored one")
		})
	}
}
