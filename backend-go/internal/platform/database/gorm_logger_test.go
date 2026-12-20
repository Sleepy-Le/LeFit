package database

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSlowSQLLoggerOmitsSQL(t *testing.T) {
	var buf strings.Builder
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	slow := NewSlowLogger(log, time.Nanosecond)

	slow.Trace(
		context.Background(),
		time.Now().Add(-time.Second),
		func() (string, int64) {
			return "SELECT * FROM users WHERE email = 'alice@example.com'", 1
		},
		nil,
	)

	var entry map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &entry))
	require.Equal(t, "slow_sql", entry["msg"])
	require.NotContains(t, entry, "sql")
	require.Equal(t, float64(1), entry["rows"])
	require.Greater(t, entry["elapsed_ms"], float64(0))
}

func TestSlowSQLLoggerSkipsFastSQL(t *testing.T) {
	var buf strings.Builder
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	slow := NewSlowLogger(log, time.Hour)

	slow.Trace(
		context.Background(),
		time.Now(),
		func() (string, int64) { return "SELECT 1", 1 },
		nil,
	)

	require.Empty(t, buf.String())
}

func TestSlowSQLLoggerLogsErrors(t *testing.T) {
	var buf strings.Builder
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	slow := NewSlowLogger(log, time.Hour)

	slow.Trace(
		context.Background(),
		time.Now(),
		func() (string, int64) {
			return "SELECT * FROM users WHERE token = 'secret-token'", 0
		},
		errors.New("driver error for 'secret-token'"),
	)

	var entry map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &entry))
	require.Equal(t, "sql_error", entry["msg"])
	require.NotContains(t, entry, "sql")
	require.NotContains(t, entry, "error")
}
