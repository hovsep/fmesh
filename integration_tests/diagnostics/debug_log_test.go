package diagnostics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hovsep/fmesh"
	"github.com/hovsep/fmesh/component"
	"github.com/hovsep/fmesh/internal/testutil"
	"github.com/hovsep/fmesh/signal"
)

// mustDecodeRecords parses the JSON lines a slog.JSONHandler wrote.
func mustDecodeRecords(out *bytes.Buffer) []map[string]any {
	var records []map[string]any
	for line := range strings.Lines(out.String()) {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			panic(err)
		}
		records = append(records, r)
	}
	return records
}

// countingHandler drops every record and counts how often slog asks it whether
// a debug record is wanted.
type countingHandler struct {
	debugEnabledCalls *atomic.Int64
}

func (h countingHandler) Enabled(_ context.Context, level slog.Level) bool {
	if level == slog.LevelDebug {
		h.debugEnabledCalls.Add(1)
	}
	return false
}

func (h countingHandler) Handle(context.Context, slog.Record) error { return nil }
func (h countingHandler) WithAttrs([]slog.Attr) slog.Handler        { return h }
func (h countingHandler) WithGroup(string) slog.Handler             { return h }

// The debug records are the only place the panic stack trace is ever logged —
// it is deliberately kept out of the error message so logs stay readable — so
// if this path rots, the stack is lost with no other way to reach it.
func TestDebugLevel_LogsActivationResultsAndPanicStack(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))

	panicking := testutil.MustComponent("panicking",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(_ context.Context, _ *component.Component) error {
			panic(errors.New("boom"))
		}),
	)

	fm := testutil.MustFMesh("debug fm",
		fmesh.WithLogger(logger),
		fmesh.WithErrorHandlingStrategy(fmesh.IgnoreAll),
		fmesh.WithCyclesLimit(1),
	)
	require.NoError(t, fm.AddComponents(panicking))
	require.NoError(t, panicking.InputByName("in").PutSignals(signal.New(1)))

	_, err := fm.Run(context.Background())
	require.Error(t, err)

	records := mustDecodeRecords(&out)
	assert.True(t, slices.ContainsFunc(records, func(r map[string]any) bool { return r["msg"] == "cycle started" }))

	i := slices.IndexFunc(records, func(r map[string]any) bool { return r["msg"] == "activation result" })
	require.GreaterOrEqual(t, i, 0, "a debug logger must get each activation result")
	result := records[i]
	assert.Equal(t, "DEBUG", result["level"])
	assert.Equal(t, "debug fm", result["mesh"])
	assert.Equal(t, "panicking", result["component"])
	assert.Equal(t, true, result["activated"])
	assert.Equal(t, "Finished with panic", result["code"],
		"the activation code must render as a name, not an integer")
	assert.Contains(t, result["error"], "boom")
	assert.Contains(t, result["stack"], "goroutine", "the stack is only ever logged here")
}

// Above the debug level fmesh writes nothing of its own: a component that logs
// nothing leaves the output empty.
func TestInfoLevel_NoFmeshRecords(t *testing.T) {
	var out bytes.Buffer

	c := testutil.MustComponent("noop",
		component.WithInputs("in"),
		component.WithOutputs("out"),
		component.WithActivationFunc(func(_ context.Context, _ *component.Component) error { return nil }),
	)

	fm := testutil.MustFMesh("quiet fm", fmesh.WithLogger(slog.New(slog.NewTextHandler(&out, nil))))
	require.NoError(t, fm.AddComponents(c))
	require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))

	_, err := fm.Run(context.Background())
	require.NoError(t, err)
	assert.Empty(t, out.String())
}

// Above the debug level the default AfterCycle hook skips its loop over the
// results: slog is asked about the debug level a few times per cycle, not once
// per activation result.
func TestInfoLevel_SkipsActivationResultLoop(t *testing.T) {
	const n = 50
	components := make([]*component.Component, 0, n)
	for i := range n {
		components = append(components, testutil.MustComponent(fmt.Sprintf("c%02d", i),
			component.WithInputs("in"),
			component.WithActivationFunc(func(_ context.Context, _ *component.Component) error { return nil }),
		))
	}

	var calls atomic.Int64
	fm := testutil.MustFMesh("busy fm", fmesh.WithLogger(slog.New(countingHandler{debugEnabledCalls: &calls})))
	require.NoError(t, fm.AddComponents(components...))
	for _, c := range components {
		require.NoError(t, c.InputByName("in").PutSignals(signal.New(1)))
	}

	_, err := fm.Run(context.Background())
	require.NoError(t, err)
	assert.Less(t, calls.Load(), int64(n), "the result loop must not run when debug is disabled")
}

// A component inherits the mesh logger, so one handler gets every component's
// records, each carrying the mesh and component names as attributes.
func TestComponentRecordsCarryMeshAndComponent(t *testing.T) {
	var out bytes.Buffer

	c := testutil.MustComponent("greeter",
		component.WithInputs("in"),
		component.WithActivationFunc(func(ctx context.Context, this *component.Component) error {
			this.Logger().InfoContext(ctx, "greeting", "name", this.InputByName("in").Signals().FirstPayloadOrDefault(""))
			return nil
		}),
	)

	fm := testutil.MustFMesh("greetings", fmesh.WithLogger(slog.New(slog.NewJSONHandler(&out, nil))))
	require.NoError(t, fm.AddComponents(c))
	require.NoError(t, c.InputByName("in").PutSignals(signal.New("world")))

	_, err := fm.Run(context.Background())
	require.NoError(t, err)

	records := mustDecodeRecords(&out)
	require.Len(t, records, 1)
	assert.Equal(t, "greeting", records[0]["msg"])
	assert.Equal(t, "greetings", records[0]["mesh"])
	assert.Equal(t, "greeter", records[0]["component"])
	assert.Equal(t, "world", records[0]["name"])
}
