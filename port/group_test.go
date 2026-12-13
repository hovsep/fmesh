package port

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewDirectedGroups(t *testing.T) {
	type args struct {
		names []string
	}
	tests := []struct {
		name    string
		args    args
		wantLen int
	}{
		{
			name: "empty group",
			args: args{
				names: nil,
			},
			wantLen: 0,
		},
		{
			name: "non-empty group",
			args: args{
				names: []string{"p1", "p2"},
			},
			wantLen: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inputs := newInputGroup(tt.args.names...)
			assert.Equal(t, tt.wantLen, inputs.Len())
			assert.True(t, inputs.Every(func(p *Port) bool { return p.IsInput() }))

			outputs := newOutputGroup(tt.args.names...)
			assert.Equal(t, tt.wantLen, outputs.Len())
			assert.True(t, outputs.Every(func(p *Port) bool { return p.IsOutput() }))
		})
	}
}

func TestGroup_With(t *testing.T) {
	type args struct {
		ports []*Port
	}
	tests := []struct {
		name       string
		group      *Group
		args       args
		assertions func(t *testing.T, group *Group)
	}{
		{
			name:  "adding nothing to empty group",
			group: newGroup(),
			args: args{
				ports: nil,
			},
			assertions: func(t *testing.T, group *Group) {
				assert.Zero(t, group.Len())
			},
		},
		{
			name:  "adding to empty group",
			group: newGroup(),
			args: args{
				ports: slices.Collect(newOutputGroup("p1", "p2", "p3").All()),
			},
			assertions: func(t *testing.T, group *Group) {
				assert.Equal(t, 3, group.Len())
			},
		},
		{
			name:  "adding to non-empty group",
			group: newOutputGroup("p1", "p2", "p3"),
			args: args{
				ports: slices.Collect(newOutputGroup("p4", "p5", "p6").All()),
			},
			assertions: func(t *testing.T, group *Group) {
				assert.Equal(t, 6, group.Len())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.group.add(tt.args.ports...)
			if tt.assertions != nil {
				tt.assertions(t, tt.group)
			}
		})
	}
}

func TestGroup_Filter(t *testing.T) {
	t.Run("filters matching ports", func(t *testing.T) {
		group := newOutputGroup("a1", "a2", "b1")
		filtered := group.Filter(func(p *Port) bool {
			return p.Name()[0] == 'a'
		})
		assert.Equal(t, 2, filtered.Len())
	})
}

// TestGroup_PromotedReadSurface smoke-checks the read methods promoted from
// internal/collection.Slice; that package's suite is their source of truth.
func TestGroup_PromotedReadSurface(t *testing.T) {
	group := newOutputGroup("p2", "p1")
	assert.Equal(t, 2, group.Len())
	assert.Equal(t, "p2", group.First().Name(), "traversal is insertion-ordered")
	assert.True(t, group.Any(func(p *Port) bool { return p.Name() == "p1" }))
	assert.Nil(t, newGroup().First(), "empty group yields nil, not a zero Port")
}
