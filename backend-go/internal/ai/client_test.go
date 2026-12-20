package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
)

func TestStreamChatSendsHeadersAndParsesEvents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/chat/stream" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Internal-Key") != "secret" {
			t.Errorf("missing internal key")
		}
		if r.Header.Get("X-Request-ID") != "req-1" {
			t.Errorf("unexpected request id %q", r.Header.Get("X-Request-ID"))
		}
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("unexpected accept %q", r.Header.Get("Accept"))
		}
		var payload StreamRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		if payload.Question != "今天练什么" {
			t.Errorf("unexpected question %q", payload.Question)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "event: meta\ndata: {\"selected_agent\":\"general\"}\n\n")
		fmt.Fprint(w, "event: delta\ndata: {\"content\":\"先热身\"}\n\n")
		fmt.Fprint(w, "event: done\ndata: {\"finish_reason\":\"completed\"}\n\n")
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second, nil)
	var events []Event

	err := client.StreamChat(context.Background(), StreamRequest{
		RequestID: "req-1",
		UserID:    1,
		SessionID: 2,
		Question:  "今天练什么",
	}, func(event Event) error {
		events = append(events, event)
		return nil
	})

	require.NoError(t, err)
	require.Len(t, events, 3)
	require.Equal(t, "meta", events[0].Name)
	require.Equal(t, "delta", events[1].Name)
	require.Equal(t, "done", events[2].Name)
}

func TestStreamChatMapsCapabilityError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		fmt.Fprint(w, `{"code":3001,"error_key":"AI_CAPABILITY_NOT_AVAILABLE","message":"该能力暂未开放"}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second, nil)
	err := client.StreamChat(context.Background(), StreamRequest{RequestID: "req-2"}, func(Event) error { return nil })

	requireAppErr(t, err, apperr.ErrAICapabilityNotAvailable)
}

func TestStreamChatMapsInvalidStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "event: delta\ndata: not-json\n\n")
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second, nil)
	err := client.StreamChat(context.Background(), StreamRequest{RequestID: "req-3"}, func(Event) error { return nil })

	requireAppErr(t, err, apperr.ErrAIInvalidOutput)
}

func TestStreamChatMapsResponseHeaderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", 50*time.Millisecond, nil)
	err := client.StreamChat(context.Background(), StreamRequest{RequestID: "req-4"}, func(Event) error { return nil })

	requireAppErr(t, err, apperr.ErrAIUpstreamTimeout)
}

func TestGenerateTitleAndSummary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Key") != "secret" {
			t.Errorf("missing internal key")
		}
		switch r.URL.Path {
		case "/internal/v1/chat/title":
			fmt.Fprint(w, `{"code":0,"error_key":"","message":"","data":{"title":"减脂答疑"}}`)
		case "/internal/v1/chat/summary":
			fmt.Fprint(w, `{"code":0,"error_key":"","message":"","data":{"summary":"摘要内容"}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second, nil)
	title, err := client.GenerateTitle(context.Background(), TitleRequest{
		RequestID: "req-title", UserID: 1, SessionID: 2, Question: "问题",
	})
	require.NoError(t, err)
	require.Equal(t, "减脂答疑", title)

	summary, err := client.Summarize(context.Background(), SummaryRequest{
		RequestID: "req-summary", UserID: 1, SessionID: 2,
		Messages: []HistoryMessage{{MessageID: "m1", Role: "user", Content: "问题"}},
	})
	require.NoError(t, err)
	require.Equal(t, "摘要内容", summary)
}

func TestDeleteThreadSendsInternalRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/internal/v1/threads/thread-1" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Internal-Key") != "secret" {
			t.Errorf("missing internal key")
		}
		if r.Header.Get("X-Request-ID") != "req-delete" {
			t.Errorf("unexpected request id %q", r.Header.Get("X-Request-ID"))
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second, nil)
	require.NoError(t, client.DeleteThread(context.Background(), "thread-1", "req-delete"))
}

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, target.Code, appErr.Code)
	require.Equal(t, target.Key, appErr.Key)
}
