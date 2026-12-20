package logging

import (
	"log/slog"
	"os"
)

func New(level string) *slog.Logger {
	lvl := slog.LevelInfo
	if level == "debug" {
		lvl = slog.LevelDebug
	}
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl, ReplaceAttr: safeAttr})
	return slog.New(handler)
}

// Only structured, operational fields belong on the shared container stream.
// Actor and target identifiers stay in restricted audit/consent tables.
func safeAttr(_ []string, a slog.Attr) slog.Attr {
	switch a.Key {
	case slog.TimeKey, slog.LevelKey, slog.MessageKey, "purpose", "request_id", "method", "path", "status",
		"latency_ms", "threshold_ms", "error_code", "error_key", "duration_ms", "elapsed_ms", "rows",
		"tokens_in", "tokens_out", "count", "retries", "target", "operation", "action", "version", "review_version", "dependency", "field":
		return a
	}
	return slog.Attr{}
}
