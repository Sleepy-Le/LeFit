package service

import (
	"context"
	"io"
	"log/slog"
	"time"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/platform/ossstore"
)

type loggedStore struct {
	inner      ObjectStore
	log        *slog.Logger
	retryCount int
}

func newLoggedStore(inner ObjectStore, log *slog.Logger) ObjectStore {
	if inner == nil {
		return nil
	}
	if log == nil {
		log = slog.Default()
	}
	return &loggedStore{inner: inner, log: log, retryCount: 1}
}

func (s *loggedStore) Bucket() string {
	return s.inner.Bucket()
}

func (s *loggedStore) PublicEndpoint() string {
	return s.inner.PublicEndpoint()
}

func (s *loggedStore) PresignTTL() time.Duration {
	return s.inner.PresignTTL()
}

func (s *loggedStore) AssumePutObject(
	ctx context.Context,
	objectKey, sessionName string,
	ttl time.Duration,
) (*ossstore.TemporaryCredentials, error) {
	start := time.Now()
	value, err := s.inner.AssumePutObject(ctx, objectKey, sessionName, ttl)
	s.logCall("AssumePutObject", start, 0, err)
	return value, err
}

func (s *loggedStore) HeadObject(
	ctx context.Context,
	objectKey string,
) (*ossstore.ObjectMeta, error) {
	start := time.Now()
	value, err := s.inner.HeadObject(ctx, objectKey)
	s.logCall("HeadObject", start, 0, err)
	return value, err
}

func (s *loggedStore) ReadObject(
	ctx context.Context,
	objectKey string,
) (io.ReadCloser, error) {
	start := time.Now()
	value, err := s.inner.ReadObject(ctx, objectKey)
	retries := 0
	if err != nil && s.retryCount > 0 {
		retries = 1
		if value != nil {
			_ = value.Close()
		}
		value, err = s.inner.ReadObject(ctx, objectKey)
	}
	s.logCall("ReadObject", start, retries, err)
	return value, err
}

func (s *loggedStore) DeleteObject(ctx context.Context, objectKey string) error {
	start := time.Now()
	err := s.inner.DeleteObject(ctx, objectKey)
	s.logCall("DeleteObject", start, 0, err)
	return err
}

func (s *loggedStore) PutObject(
	ctx context.Context,
	objectKey string,
	reader io.Reader,
	size int64,
	contentType string,
) error {
	start := time.Now()
	err := s.inner.PutObject(ctx, objectKey, reader, size, contentType)
	retries := 0
	if err != nil && s.retryCount > 0 {
		if seeker, ok := reader.(io.Seeker); ok {
			if _, seekErr := seeker.Seek(0, io.SeekStart); seekErr == nil {
				retries = 1
				err = s.inner.PutObject(ctx, objectKey, reader, size, contentType)
			}
		}
	}
	s.logCall("PutObject", start, retries, err)
	return err
}

func (s *loggedStore) SignGetURL(
	ctx context.Context,
	objectKey string,
	ttl time.Duration,
) (string, error) {
	start := time.Now()
	value, err := s.inner.SignGetURL(ctx, objectKey, ttl)
	s.logCall("SignGetURL", start, 0, err)
	return value, err
}

func (s *loggedStore) ImageInfo(
	ctx context.Context,
	objectKey string,
) (*ossstore.ImageInfo, error) {
	start := time.Now()
	value, err := s.inner.ImageInfo(ctx, objectKey)
	s.logCall("ImageInfo", start, 0, err)
	return value, err
}

func (s *loggedStore) logCall(operation string, start time.Time, retries int, err error) {
	status := "ok"
	level := slog.LevelInfo
	if err != nil {
		status = "error"
		level = slog.LevelWarn
	}
	attrs := []any{
		"target", "oss",
		"operation", operation,
		"duration_ms", time.Since(start).Milliseconds(),
		"status", status,
		"retries", retries,
	}
	if err != nil {
		attrs = append(attrs, "error_class", apperr.LogValue(err))
	}
	s.log.Log(context.Background(), level, "oss_upstream_call", attrs...)
}
