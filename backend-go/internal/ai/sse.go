package ai

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

var allowedEvents = map[string]bool{
	"meta":     true,
	"progress": true,
	"delta":    true,
	"sources":  true,
	"result":   true,
	"done":     true,
	"error":    true,
}

func ParseSSE(ctx context.Context, reader io.Reader, onEvent func(Event) error) error {
	buffered := bufio.NewReaderSize(reader, 256<<10)
	var eventName string
	var data []byte

	dispatch := func() error {
		if eventName == "" {
			if len(data) > 0 {
				return errors.New("sse data without event name")
			}
			return nil
		}
		if !allowedEvents[eventName] {
			return fmt.Errorf("unsupported sse event %q", eventName)
		}
		if len(data) == 0 {
			return fmt.Errorf("sse event %q has no data", eventName)
		}
		if !json.Valid(data) {
			return fmt.Errorf("sse event %q has invalid json", eventName)
		}
		event := Event{Name: eventName, Data: append(json.RawMessage(nil), data...)}
		eventName = ""
		data = nil
		return onEvent(event)
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, readErr := buffered.ReadSlice('\n')
		line := string(raw)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return readErr
		}
		if errors.Is(readErr, io.EOF) && line == "" {
			break
		}

		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if err := dispatch(); err != nil {
				return err
			}
		case strings.HasPrefix(line, ":"):
			continue
		case strings.HasPrefix(line, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if len(data) > 0 {
				return errors.New("sse event has multiple data lines")
			}
			data = []byte(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		default:
			// id/retry and unknown fields are ignored.
		}

		if errors.Is(readErr, io.EOF) {
			break
		}
	}

	if eventName != "" || len(data) > 0 {
		return errors.New("sse stream ended with an unterminated event")
	}
	return nil
}
