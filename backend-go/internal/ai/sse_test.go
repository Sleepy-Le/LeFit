package ai

import (
	"context"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func TestParseSSEHandlesChunkingAndUTF8(t *testing.T) {
	input := ": ping\n\n" +
		"event: meta\n" +
		"data: {\"request_id\":\"r1\",\"text\":\"你好\"}\n\n" +
		"event: delta\n" +
		"data: {\"content\":\"世界\"}\n\n"
	var events []Event

	err := ParseSSE(context.Background(), iotest.OneByteReader(strings.NewReader(input)), func(event Event) error {
		events = append(events, event)
		return nil
	})

	require.NoError(t, err)
	require.Len(t, events, 2)
	require.Equal(t, "meta", events[0].Name)
	require.JSONEq(t, `{"request_id":"r1","text":"你好"}`, string(events[0].Data))
	require.Equal(t, "delta", events[1].Name)
	require.JSONEq(t, `{"content":"世界"}`, string(events[1].Data))
}

func TestParseSSEHandlesCRLF(t *testing.T) {
	input := "event: done\r\ndata: {\"message_id\":\"m1\"}\r\n\r\n"
	var events []Event

	err := ParseSSE(context.Background(), strings.NewReader(input), func(event Event) error {
		events = append(events, event)
		return nil
	})

	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, "done", events[0].Name)
}

func TestParseSSERejectsMultipleDataLines(t *testing.T) {
	input := "event: delta\ndata: {\"content\":\"a\"}\ndata: {\"content\":\"b\"}\n\n"

	err := ParseSSE(context.Background(), strings.NewReader(input), func(Event) error { return nil })

	require.Error(t, err)
	require.Contains(t, err.Error(), "multiple data lines")
}

func TestParseSSERejectsUnknownEvent(t *testing.T) {
	input := "event: unknown\ndata: {}\n\n"

	err := ParseSSE(context.Background(), strings.NewReader(input), func(Event) error { return nil })

	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported sse event")
}

func TestParseSSERejectsUnterminatedEvent(t *testing.T) {
	input := "event: delta\ndata: {\"content\":\"a\"}\n"

	err := ParseSSE(context.Background(), strings.NewReader(input), func(Event) error { return nil })

	require.Error(t, err)
	require.Contains(t, err.Error(), "unterminated")
}

func TestParseSSEStopsOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	input := "event: delta\ndata: {\"content\":\"a\"}\n\n"

	err := ParseSSE(ctx, strings.NewReader(input), func(Event) error { return nil })

	require.ErrorIs(t, err, context.Canceled)
}
