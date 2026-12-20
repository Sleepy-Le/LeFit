package logging

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestContainerFields(t *testing.T) {
	var b strings.Builder
	l := slog.New(slog.NewJSONHandler(&b, &slog.HandlerOptions{ReplaceAttr: safeAttr}))
	l.Error("fixture", "request_id", "test-1234", "user_id", 1234567, "error", errors.New("MARKER"), "body", "MARKER", "stack", "MARKER")
	if strings.Contains(b.String(), "MARKER") || strings.Contains(b.String(), "user_id") || !strings.Contains(b.String(), "test-1234") {
		t.Fatal("unexpected log fields")
	}
}
