package logx

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    slog.Level
		wantErr bool
	}{
		{name: "default", value: "", want: slog.LevelInfo},
		{name: "info", value: "info", want: slog.LevelInfo},
		{name: "debug", value: "debug", want: slog.LevelDebug},
		{name: "error", value: "error", want: slog.LevelError},
		{name: "invalid", value: "warn", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLevel(tt.value)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLoggerWritesJSONWithRequestIDAndSource(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf, slog.LevelDebug)
	ctx := With(context.Background(), logger.With("request_id", "tg-1"))

	logger.Info("info.event", "a", 1)
	logger.Debug("debug.event", "b", 2)
	Error(ctx, "error.event", "c", 3)

	lines := bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n"))
	require.Len(t, lines, 3)

	levels := []string{"INFO", "DEBUG", "ERROR"}
	for i, line := range lines {
		var record map[string]any
		require.NoError(t, json.Unmarshal(line, &record), "line %d", i)
		assert.Equal(t, levels[i], record["level"])
		assert.NotEmpty(t, record["time"])
		assert.NotEmpty(t, record["msg"])
		source, ok := record["source"].(map[string]any)
		require.True(t, ok, "source is missing")
		assert.NotEmpty(t, source["file"])
		assert.NotEmpty(t, source["line"])
		if i == 2 {
			assert.Equal(t, "tg-1", record["request_id"])
			assert.Contains(t, source["file"], "logx_test.go")
		}
	}
}

func TestFailWritesErrorEntry(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf, slog.LevelDebug)
	ctx := With(context.Background(), logger.With("request_id", "tg-2"))
	st := &fakeStore{}

	id := Fail(ctx, st, "telegram.request_failed", assert.AnError, "operation", "send")
	assert.Equal(t, int64(7), id)
	assert.Equal(t, "telegram.request_failed", st.operation)
	assert.Equal(t, "send", st.details["operation"])

	var record map[string]any
	require.NoError(t, json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record))
	assert.Equal(t, "ERROR", record["level"])
	assert.Equal(t, "telegram.request_failed", record["msg"])
	assert.Equal(t, float64(7), record["error_id"])
	assert.Equal(t, "tg-2", record["request_id"])
	source, ok := record["source"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, source["file"], "logx_test.go")
}

type fakeStore struct {
	operation string
	details   map[string]any
}

func (s *fakeStore) LogError(_ context.Context, operation string, _ error, details map[string]any) (int64, error) {
	s.operation = operation
	s.details = details
	return 7, nil
}
