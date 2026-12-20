package stream

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
)

var (
	ErrClosed     = errors.New("stream closed")
	allowedEvents = map[string]bool{
		"meta":     true,
		"progress": true,
		"delta":    true,
		"sources":  true,
		"result":   true,
		"done":     true,
		"error":    true,
	}
)

type Writer struct {
	mu      sync.Mutex
	w       io.Writer
	flusher http.Flusher
	closed  bool
}

func New(w io.Writer, flusher http.Flusher) *Writer {
	return &Writer{w: w, flusher: flusher}
}

func (w *Writer) Event(name string, data any) error {
	if !allowedEvents[name] {
		return fmt.Errorf("unsupported event %q", name)
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return ErrClosed
	}
	if _, err := fmt.Fprintf(w.w, "event: %s\ndata: %s\n\n", name, payload); err != nil {
		return err
	}
	w.flusher.Flush()
	return nil
}

func (w *Writer) Heartbeat() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return ErrClosed
	}
	if _, err := io.WriteString(w.w, ": ping\n\n"); err != nil {
		return err
	}
	w.flusher.Flush()
	return nil
}

func (w *Writer) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
}
