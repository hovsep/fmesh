package port

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/hovsep/fmesh/signal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Local helpers: this in-package test cannot import internal/testutil
// (testutil imports port).

// mustInput is a test helper that panics if NewInput returns an error.
func mustInput(name string) *Port {
	p, err := NewInput(name)
	if err != nil {
		panic(err)
	}
	return p
}

// mustOutput is a test helper that panics if NewOutput returns an error.
func mustOutput(name string) *Port {
	p, err := NewOutput(name)
	if err != nil {
		panic(err)
	}
	return p
}

func TestPort_HasSignals(t *testing.T) {
	tests := []struct {
		name string
		port *Port
		want bool
	}{
		{
			name: "empty port",
			port: mustOutput("emptyPort"),
			want: false,
		},
		{
			name: "port has signals",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignals(signal.New(123)))
				return p
			}(),
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.port.HasSignals())
		})
	}
}

func TestPort_Signals(t *testing.T) {
	tests := []struct {
		name       string
		port       *Port
		assertions func(t *testing.T, group *signal.Group)
	}{
		{
			name: "empty signals",
			port: mustOutput("noSignal"),
			assertions: func(t *testing.T, group *signal.Group) {
				assert.True(t, group.IsEmpty())
			},
		},
		{
			name: "with signal",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignals(signal.New(123)))
				return p
			}(),
			assertions: func(t *testing.T, group *signal.Group) {
				assert.Equal(t, 1, group.Len())
				assert.Equal(t, 123, group.FirstPayloadOrNil())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.port.Signals()
			if tt.assertions != nil {
				tt.assertions(t, got)
			}
		})
	}
}

func TestPort_Clear(t *testing.T) {
	tests := []struct {
		name       string
		before     *Port
		assertions func(t *testing.T, p *Port)
	}{
		{
			name: "happy path",
			before: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignals(signal.New(111)))
				return p
			}(),
			assertions: func(t *testing.T, p *Port) {
				assert.False(t, p.HasSignals())
			},
		},
		{
			name:   "cleaning empty port",
			before: mustOutput("emptyPort"),
			assertions: func(t *testing.T, p *Port) {
				assert.False(t, p.HasSignals())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.before.Clear(context.Background())
			require.NoError(t, err)
			if tt.assertions != nil {
				tt.assertions(t, tt.before)
			}
		})
	}
}

func TestPort_PipeTo(t *testing.T) {
	out1 := mustOutput("out1")
	out2 := mustOutput("out2")
	out3 := mustOutput("out3")
	in1 := mustInput("in1")
	in2 := mustInput("in2")
	in3 := mustInput("in3")

	tests := []struct {
		name       string
		before     *Port
		toPorts    []*Port
		wantErr    bool
		assertions func(t *testing.T, portAfter *Port)
	}{
		{
			name:    "happy path",
			before:  out1,
			toPorts: []*Port{in2, in3},
			wantErr: false,
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, 2, portAfter.Pipes().Len())
			},
		},
		{
			name:    "nil port is not allowed",
			before:  out3,
			toPorts: []*Port{in2, nil},
			wantErr: true,
		},
		{
			name:    "piping from input ports is not allowed",
			before:  in1,
			toPorts: []*Port{in2, out2},
			wantErr: true,
		},
		{
			name:    "piping to output ports is not allowed",
			before:  out2,
			toPorts: []*Port{out3},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.before.PipeTo(tt.toPorts...)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			if tt.assertions != nil {
				tt.assertions(t, tt.before)
			}
		})
	}
}

func TestPort_PutSignals(t *testing.T) {
	type args struct {
		signals []*signal.Signal
	}
	tests := []struct {
		name       string
		port       *Port
		args       args
		assertions func(t *testing.T, portAfter *Port)
	}{
		{
			name: "single signal to empty port",
			port: mustOutput("emptyPort"),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11}, slices.Collect(portAfter.Signals().Payloads()))
			},
			args: func() args {
				signals := slices.Collect(signal.NewGroup(11).All())
				return args{signals: signals}
			}(),
		},
		{
			name: "multiple signals to empty port",
			port: mustOutput("p"),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11, 12}, slices.Collect(portAfter.Signals().Payloads()))
			},
			args: func() args {
				signals := slices.Collect(signal.NewGroup(11, 12).All())
				return args{signals: signals}
			}(),
		},
		{
			name: "single signal to port with single signal",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignals(signal.New(11)))
				return p
			}(),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11, 12}, slices.Collect(portAfter.Signals().Payloads()))
			},
			args: func() args {
				signals := slices.Collect(signal.NewGroup(12).All())
				return args{signals: signals}
			}(),
		},
		{
			name: "single signal to port with multiple signals",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(11, 12)))
				return p
			}(),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11, 12, 13}, slices.Collect(portAfter.Signals().Payloads()))
			},
			args: func() args {
				signals := slices.Collect(signal.NewGroup(13).All())
				return args{signals: signals}
			}(),
		},
		{
			name: "multiple signals to port with multiple signals",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(55, 66)))
				return p
			}(),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{55, 66, 13, 14}, slices.Collect(portAfter.Signals().Payloads()))
			},
			args: func() args {
				signals := slices.Collect(signal.NewGroup(13, 14).All())
				return args{signals: signals}
			}(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.port.PutSignals(tt.args.signals...)
			require.NoError(t, err)
			if tt.assertions != nil {
				tt.assertions(t, tt.port)
			}
		})
	}
}

func TestPort_PutPayloads(t *testing.T) {
	tests := []struct {
		name       string
		port       *Port
		payloads   []any
		assertions func(t *testing.T, portAfter *Port)
	}{
		{
			name: "single payload to empty port",
			port: mustOutput("emptyPort"),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11}, slices.Collect(portAfter.Signals().Payloads()))
			},
			payloads: []any{11},
		},
		{
			name: "multiple signals to empty port",
			port: mustOutput("p"),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11, 12}, slices.Collect(portAfter.Signals().Payloads()))
			},
			payloads: []any{11, 12},
		},
		{
			name: "single signal to port with single signal",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignals(signal.New(11)))
				return p
			}(),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11, 12}, slices.Collect(portAfter.Signals().Payloads()))
			},
			payloads: []any{12},
		},
		{
			name: "single signal to port with multiple signals",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(11, 12)))
				return p
			}(),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{11, 12, 13}, slices.Collect(portAfter.Signals().Payloads()))
			},
			payloads: []any{13},
		},
		{
			name: "multiple signals to port with multiple signals",
			port: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(55, 66)))
				return p
			}(),
			assertions: func(t *testing.T, portAfter *Port) {
				assert.Equal(t, []any{55, 66, 13, 14}, slices.Collect(portAfter.Signals().Payloads()))
			},
			payloads: []any{13, 14},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.port.PutPayloads(tt.payloads...)
			require.NoError(t, err)
			if tt.assertions != nil {
				tt.assertions(t, tt.port)
			}
		})
	}
}

func TestNewPort(t *testing.T) {
	type args struct {
		name string
	}
	tests := []struct {
		name string
		args args
	}{
		{
			name: "empty name is valid",
			args: args{name: ""},
		},
		{
			name: "with name",
			args: args{name: "p1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewOutput(tt.args.name)
			require.NoError(t, err)
			assert.Equal(t, tt.args.name, p.Name())
		})
	}
}

func TestPort_Direction(t *testing.T) {
	tests := []struct {
		name string
		port *Port
		want Direction
	}{
		{
			name: "explicitly set to input",
			port: mustInput("p"),
			want: DirectionIn,
		},
		{
			name: "explicitly set to output",
			port: mustOutput("p"),
			want: DirectionOut,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.port.Direction())

			// Also verify IsInput() and IsOutput() consistency
			if tt.want == DirectionIn {
				assert.True(t, tt.port.IsInput())
				assert.False(t, tt.port.IsOutput())
			} else {
				assert.False(t, tt.port.IsInput())
				assert.True(t, tt.port.IsOutput())
			}
		})
	}
}

func TestPort_HasPipes(t *testing.T) {
	tests := []struct {
		name string
		port *Port
		want bool
	}{
		{
			name: "no pipes",
			port: mustOutput("p"),
			want: false,
		},
		{
			name: "with pipes",
			port: func() *Port {
				p := mustOutput("p1")
				require.NoError(t, p.PipeTo(mustInput("p2")))
				return p
			}(),
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.port.HasPipes())
		})
	}
}

func TestPort_Flush(t *testing.T) {
	tests := []struct {
		name       string
		srcPort    *Port
		wantErr    bool
		assertions func(t *testing.T, srcPort *Port)
	}{
		{
			name: "port with signals and no pipes is not flushed",
			srcPort: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
				return p
			}(),
			assertions: func(t *testing.T, srcPort *Port) {
				assert.True(t, srcPort.HasSignals())
				assert.Equal(t, 3, srcPort.Signals().Len())
				assert.False(t, srcPort.HasPipes())
			},
		},
		{
			name: "empty port with pipes is not flushed",
			srcPort: func() *Port {
				p := mustOutput("p")
				require.NoError(t, p.PipeTo(mustInput("p1"), mustInput("p2")))
				return p
			}(),
			assertions: func(t *testing.T, srcPort *Port) {
				assert.False(t, srcPort.HasSignals())
				assert.True(t, srcPort.HasPipes())
			},
		},
		{
			name: "flush to empty ports",
			srcPort: func() *Port {
				dst1 := mustInput("p1")
				dst2 := mustInput("p2")
				p := mustOutput("p")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
				require.NoError(t, p.PipeTo(dst1, dst2))
				return p
			}(),
			assertions: func(t *testing.T, srcPort *Port) {
				assert.False(t, srcPort.HasSignals())
				assert.True(t, srcPort.HasPipes())
				destPorts := slices.Collect(srcPort.Pipes().All())
				for _, destPort := range destPorts {
					assert.True(t, destPort.HasSignals())
					assert.Equal(t, 3, destPort.Signals().Len())
					allPayloads := slices.Collect(destPort.Signals().Payloads())
					assert.Contains(t, allPayloads, 1)
					assert.Contains(t, allPayloads, 2)
					assert.Contains(t, allPayloads, 3)
				}
			},
		},
		{
			name: "flush to non empty ports",
			srcPort: func() *Port {
				dst1 := mustInput("p1")
				dst2 := mustInput("p2")
				require.NoError(t, dst1.PutSignalGroups(signal.NewGroup(4, 5, 6)))
				require.NoError(t, dst2.PutSignalGroups(signal.NewGroup(7, 8, 9)))
				p := mustOutput("p")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
				require.NoError(t, p.PipeTo(dst1, dst2))
				return p
			}(),
			assertions: func(t *testing.T, srcPort *Port) {
				assert.False(t, srcPort.HasSignals())
				assert.True(t, srcPort.HasPipes())
				destPorts := slices.Collect(srcPort.Pipes().All())
				for _, destPort := range destPorts {
					assert.True(t, destPort.HasSignals())
					assert.Equal(t, 6, destPort.Signals().Len())
					allPayloads := slices.Collect(destPort.Signals().Payloads())
					assert.Contains(t, allPayloads, 1)
					assert.Contains(t, allPayloads, 2)
					assert.Contains(t, allPayloads, 3)
				}
			},
		},
		{
			name: "GUARDRAIL: cannot flush input port",
			srcPort: func() *Port {
				p := mustInput("input1")
				require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
				return p
			}(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.srcPort.Flush(context.Background())
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "cannot flush input port")
			} else {
				require.NoError(t, err)
			}
			if tt.assertions != nil {
				tt.assertions(t, tt.srcPort)
			}
		})
	}
}

// Ports hold metadata in a live store; the store's own behavior is covered in the
// meta package, so this only checks the wiring.
func TestPort_Metadata(t *testing.T) {
	t.Run("Meta returns the live store", func(t *testing.T) {
		p := mustInput("p1")
		p.Meta().Set("role", "primary").Set("rate", 100.0)

		assert.Equal(t, 2, p.Meta().Len())
		assert.True(t, p.Meta().ValueIs("role", "primary"))
		assert.True(t, p.Meta().ValueIs("rate", 100.0))

		p.Meta().Clear()
		assert.Zero(t, p.Meta().Len())
	})

	t.Run("constructor options seed both value types", func(t *testing.T) {
		p, err := NewInput("p1", WithMeta("role", "primary"), WithMeta("rate", 5.0))
		require.NoError(t, err)

		assert.True(t, p.Meta().ValueIs("role", "primary"))
		assert.True(t, p.Meta().ValueIs("rate", 5.0))
	})

	t.Run("WithDescription replaces previous value", func(t *testing.T) {
		p, err := NewOutput("p1", WithDescription("first"), WithDescription("second"))
		require.NoError(t, err)
		assert.Equal(t, "second", p.Description())
	})

	t.Run("stores are per port", func(t *testing.T) {
		p1, p2 := mustInput("p1"), mustInput("p2")
		p1.Meta().Set("only", "p1")

		assert.False(t, p2.Meta().Has("only"))
	})
}

func TestPort_Pipes(t *testing.T) {
	tests := []struct {
		name              string
		port              *Port
		wantLen           int
		wantErrContaining string
	}{
		{
			name:    "no pipes",
			port:    mustOutput("p"),
			wantLen: 0,
		},
		{
			name: "with pipes",
			port: func() *Port {
				p := mustOutput("p1")
				require.NoError(t, p.PipeTo(mustInput("p2"), mustInput("p3")))
				return p
			}(),
			wantLen: 2,
		},
		{
			name: "input port has no pipes",
			port: mustInput("input1"),
			// Input ports simply have an empty pipes group
			wantLen: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.port.Pipes()
			assert.Equal(t, tt.wantLen, got.Len())
		})
	}
}

func TestPort_SignalsAccess(t *testing.T) {
	t.Run("FirstSignalPayload", func(t *testing.T) {
		p := mustOutput("p")
		require.NoError(t, p.PutSignalGroups(signal.NewGroup(4, 7, 6, 5)))
		payload, err := p.Signals().FirstPayload()
		require.NoError(t, err)
		assert.Equal(t, 4, payload)
	})
}

func TestPort_ForwardSignals(t *testing.T) {
	type args struct {
		srcPort  *Port
		destPort *Port
	}
	tests := []struct {
		name       string
		args       args
		assertions func(t *testing.T, srcPortAfter, destPortAfter *Port, err error)
	}{
		{
			name: "happy path",
			args: args{
				srcPort: func() *Port {
					p := mustOutput("p1")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
					return p
				}(),
				destPort: mustOutput("p2"),
			},
			assertions: func(t *testing.T, srcPortAfter, destPortAfter *Port, err error) {
				require.NoError(t, err)
				assert.Equal(t, 3, destPortAfter.Signals().Len())
				assert.Equal(t, 3, srcPortAfter.Signals().Len())
			},
		},
		{
			name: "signals are added to dest port",
			args: args{
				srcPort: func() *Port {
					p := mustOutput("p1")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
					return p
				}(),
				destPort: func() *Port {
					p := mustOutput("p2")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3, 4, 5, 6)))
					return p
				}(),
			},
			assertions: func(t *testing.T, srcPortAfter, destPortAfter *Port, err error) {
				require.NoError(t, err)
				assert.Equal(t, 9, destPortAfter.Signals().Len())
				assert.Equal(t, 3, srcPortAfter.Signals().Len())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ForwardSignals(context.Background(), tt.args.srcPort, tt.args.destPort)
			if tt.assertions != nil {
				tt.assertions(t, tt.args.srcPort, tt.args.destPort, err)
			}
		})
	}
}

func TestPort_ForwardWithFilter(t *testing.T) {
	type args struct {
		srcPort   *Port
		destPort  *Port
		predicate signal.Predicate
	}
	tests := []struct {
		name       string
		args       args
		assertions func(t *testing.T, srcPortAfter, destPortAfter *Port, err error)
	}{
		{
			name: "all kept",
			args: args{
				srcPort: func() *Port {
					p := mustOutput("p1")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
					return p
				}(),
				destPort: mustOutput("p2"),
				predicate: func(signal *signal.Signal) bool {
					return signal.Payload().(int) > 0
				},
			},
			assertions: func(t *testing.T, srcPortAfter, destPortAfter *Port, err error) {
				require.NoError(t, err)
				assert.Equal(t, 3, destPortAfter.Signals().Len())
				assert.Equal(t, 3, srcPortAfter.Signals().Len())
			},
		},
		{
			name: "some dropped",
			args: args{
				srcPort: func() *Port {
					p := mustOutput("p1")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(7, 8, 9, 10, 11, 12, 13)))
					return p
				}(),
				destPort: func() *Port {
					p := mustOutput("p2")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3, 4, 5, 6)))
					return p
				}(),
				predicate: func(signal *signal.Signal) bool {
					return signal.Payload().(int) > 10
				},
			},
			assertions: func(t *testing.T, srcPortAfter, destPortAfter *Port, err error) {
				require.NoError(t, err)
				assert.Equal(t, 9, destPortAfter.Signals().Len())
				assert.Equal(t, 7, srcPortAfter.Signals().Len())
			},
		},
		{
			name: "all dropped",
			args: args{
				srcPort: func() *Port {
					p := mustOutput("p1")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(7, 8, 9, 10, 11, 12, 13)))
					return p
				}(),
				destPort: func() *Port {
					p := mustOutput("p2")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3, 4, 5, 6)))
					return p
				}(),
				predicate: func(signal *signal.Signal) bool {
					return signal.Payload().(int) > 99
				},
			},
			assertions: func(t *testing.T, srcPortAfter, destPortAfter *Port, err error) {
				require.NoError(t, err)
				assert.Equal(t, 6, destPortAfter.Signals().Len())
				assert.Equal(t, 7, srcPortAfter.Signals().Len())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ForwardWithFilter(context.Background(), tt.args.srcPort, tt.args.destPort, tt.args.predicate)
			if tt.assertions != nil {
				tt.assertions(t, tt.args.srcPort, tt.args.destPort, err)
			}
		})
	}
}

func TestPort_ForwardWithMap(t *testing.T) {
	type args struct {
		srcPort    *Port
		destPort   *Port
		mapperFunc signal.Mapper
	}
	tests := []struct {
		name       string
		args       args
		assertions func(t *testing.T, srcPortAfter, destPortAfter *Port, err error)
	}{
		{
			name: "happy path",
			args: args{
				srcPort: func() *Port {
					p := mustOutput("p1")
					require.NoError(t, p.PutSignalGroups(signal.NewGroup(1, 2, 3)))
					return p
				}(),
				destPort: mustOutput("p2"),
				mapperFunc: func(sig *signal.Signal) *signal.Signal {
					return sig.WithMeta("l1", "v1")
				},
			},
			assertions: func(t *testing.T, srcPortAfter, destPortAfter *Port, err error) {
				require.NoError(t, err)
				assert.Equal(t, 3, destPortAfter.Signals().Len())
				assert.Equal(t, 3, srcPortAfter.Signals().Len())
				assert.True(t, destPortAfter.Signals().Every(signal.MetaEquals("l1", "v1")))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ForwardWithMap(context.Background(), tt.args.srcPort, tt.args.destPort, tt.args.mapperFunc)
			if tt.assertions != nil {
				tt.assertions(t, tt.args.srcPort, tt.args.destPort, err)
			}
		})
	}
}

func TestPort_NilReceiverNamesTheCause(t *testing.T) {
	// A lookup by a name no port has returns nil, deliberately. Before the guard
	// that nil reached a field access several frames later, and the panic read
	// "invalid memory address" at a line that was not the mistake.
	var missing *Port

	calls := map[string]func(){
		"Signals":     func() { missing.Signals() },
		"HasSignals":  func() { missing.HasSignals() },
		"PutSignals":  func() { _ = missing.PutSignals(signal.New(1)) },
		"PutPayloads": func() { _ = missing.PutPayloads(1) },
		"PutSignalGroups": func() {
			_ = missing.PutSignalGroups(signal.NewGroup(1))
		},
		// With no groups the loop never runs, so only the guard stops a nil port
		// from reporting success.
		"PutSignalGroups without groups": func() { _ = missing.PutSignalGroups() },
		"Flush":                          func() { _ = missing.Flush(context.Background()) },
		"Pipes":                          func() { _ = missing.Pipes() },
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			assert.PanicsWithError(t, ErrNilPort.Error(), call)
		})
	}
}

func TestPort_NilSourceStillReportsPipeToAsError(t *testing.T) {
	// PipeTo is the one lookup-adjacent method that already handled nil, through
	// validatePipe. It must keep returning an error rather than joining the
	// panicking group above.
	var missing *Port

	err := missing.PipeTo(mustInput("in"))

	require.ErrorIs(t, err, ErrNilPort)
}

func TestPort_PipeToRecordsBothEnds(t *testing.T) {
	t.Run("each end lists the other", func(t *testing.T) {
		out, in1, in2 := mustOutputPort(t, "out"), mustInputPort(t, "in1"), mustInputPort(t, "in2")
		require.NoError(t, out.PipeTo(in1, in2))
		require.NoError(t, out.PipeTo(in1))

		assert.Equal(t, []*Port{in1, in2, in1}, slices.Collect(out.Pipes().All()))
		assert.Equal(t, []*Port{out, out}, slices.Collect(in1.Pipes().All()), "piping twice is recorded twice")
		assert.Equal(t, []*Port{out}, slices.Collect(in2.Pipes().All()))
	})

	t.Run("a pipe whose hook fails is removed from both ends", func(t *testing.T) {
		out, in := mustOutputPort(t, "out"), mustInputPort(t, "in")
		other := mustOutputPort(t, "other")
		require.NoError(t, other.PipeTo(in))
		require.NoError(t, in.SetupHooks(func(h *Hooks) {
			h.OnInboundPipe(func(context.Context, *InboundPipeContext) error { return errors.New("no") })
		}))

		require.Error(t, out.PipeTo(in))
		assert.True(t, out.Pipes().IsEmpty())
		assert.Equal(t, []*Port{other}, slices.Collect(in.Pipes().All()))
	})
}

func mustOutputPort(t *testing.T, name string) *Port {
	t.Helper()
	p, err := NewOutput(name)
	require.NoError(t, err)
	return p
}

func mustInputPort(t *testing.T, name string) *Port {
	t.Helper()
	p, err := NewInput(name)
	require.NoError(t, err)
	return p
}
