package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestObjectStoreLogsWithoutObjectKey(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	store := newLoggedStore(&fakeStore{}, log)

	_, err := store.AssumePutObject(
		context.Background(),
		"dev/7/2026/12/secret.png",
		"session",
		time.Minute,
	)
	require.NoError(t, err)

	var entry map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &entry))
	require.Equal(t, "oss_upstream_call", entry["msg"])
	require.Equal(t, "oss", entry["target"])
	require.Equal(t, "AssumePutObject", entry["operation"])
	require.Equal(t, "ok", entry["status"])
	require.Equal(t, float64(0), entry["retries"])
	require.NotContains(t, buf.String(), "secret.png")
}

type retryOnceStore struct {
	fakeStore
	putCalls  int
	readCalls int
}

func (s *retryOnceStore) PutObject(
	_ context.Context,
	_ string,
	reader io.Reader,
	_ int64,
	_ string,
) error {
	s.putCalls++
	if s.putCalls == 1 {
		return errors.New("temporary put failure")
	}
	_, err := io.ReadAll(reader)
	return err
}

func (s *retryOnceStore) ReadObject(
	_ context.Context,
	_ string,
) (io.ReadCloser, error) {
	s.readCalls++
	if s.readCalls == 1 {
		return nil, errors.New("temporary read failure")
	}
	return io.NopCloser(strings.NewReader("ok")), nil
}

func TestObjectStoreRetriesReadAndWriteOnce(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	inner := &retryOnceStore{}
	store := newLoggedStore(inner, log)

	require.NoError(t, store.PutObject(
		context.Background(),
		"dev/7/object.png",
		bytes.NewReader([]byte("payload")),
		7,
		"image/png",
	))
	require.Equal(t, 2, inner.putCalls)

	reader, err := store.ReadObject(context.Background(), "dev/7/object.png")
	require.NoError(t, err)
	require.Equal(t, 2, inner.readCalls)
	_ = reader.Close()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 2)
	var entry map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &entry))
	require.Equal(t, float64(1), entry["retries"])
	require.NotContains(t, buf.String(), "dev/7/object.png")
}
