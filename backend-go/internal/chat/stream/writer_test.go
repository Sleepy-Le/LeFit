package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWriterEventIsSingleLineAndFlushes(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := New(recorder, recorder)

	err := writer.Event("delta", map[string]string{"content": "第一行\n第二行"})
	require.NoError(t, err)
	require.True(t, recorder.Flushed)

	body := recorder.Body.String()
	require.Contains(t, body, "event: delta\n")
	dataLines := 0
	for _, line := range bytes.Split([]byte(body), []byte("\n")) {
		if bytes.HasPrefix(line, []byte("data:")) {
			dataLines++
			var payload map[string]string
			require.NoError(t, json.Unmarshal(bytes.TrimPrefix(line, []byte("data: ")), &payload))
			require.Equal(t, "第一行\n第二行", payload["content"])
		}
	}
	require.Equal(t, 1, dataLines)
}

func TestWriterHeartbeat(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := New(recorder, recorder)

	require.NoError(t, writer.Heartbeat())
	require.Equal(t, ": ping\n\n", recorder.Body.String())
	require.True(t, recorder.Flushed)
}

func TestWriterRejectsUnknownEvent(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := New(recorder, recorder)

	require.Error(t, writer.Event("unknown", map[string]string{}))
}

func TestWriterRejectsWritesAfterClose(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := New(recorder, recorder)
	writer.Close()

	require.ErrorIs(t, writer.Event("delta", map[string]string{"content": "x"}), ErrClosed)
	require.ErrorIs(t, writer.Heartbeat(), ErrClosed)
}

type synchronizedRecorder struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	ping bool
}

func (r *synchronizedRecorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if bytes.Contains(p, []byte(": ping")) {
		r.ping = true
	}
	return r.buf.Write(p)
}

func (r *synchronizedRecorder) Flush() {}

func (r *synchronizedRecorder) hasPing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ping
}

func TestHeartbeatLoopWritesAndStops(t *testing.T) {
	recorder := &synchronizedRecorder{}
	writer := New(recorder, recorder)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	finished := make(chan struct{})

	go func() {
		HeartbeatLoop(ctx, writer, cancel, done, 5*time.Millisecond)
		close(finished)
	}()

	deadline := time.Now().Add(200 * time.Millisecond)
	for !recorder.hasPing() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	require.True(t, recorder.hasPing())

	close(done)
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("heartbeat loop did not stop")
	}
}
