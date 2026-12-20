package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"lefit/backend/internal/privacy"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"lefit/backend/internal/common/apperr"
)

type Client struct {
	baseURL   string
	secret    string
	http      *http.Client
	indexHTTP *http.Client
	log       *slog.Logger
}

func NewClient(baseURL, secret string, timeout time.Duration, log *slog.Logger) *Client {
	return NewClientWithTimeouts(baseURL, secret, timeout, 5*time.Minute, log)
}

func NewClientWithTimeouts(
	baseURL, secret string,
	timeout, indexTimeout time.Duration,
	log *slog.Logger,
) *Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	if indexTimeout <= 0 {
		indexTimeout = 5 * time.Minute
	}
	if log == nil {
		log = slog.Default()
	}
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		secret:    secret,
		http:      newHTTPClient(timeout),
		indexHTTP: newHTTPClient(indexTimeout),
		log:       log,
	}
}

func newHTTPClient(responseHeaderTimeout time.Duration) *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		IdleConnTimeout:       90 * time.Second,
	}
	return &http.Client{Transport: transport}
}

func (c *Client) StreamChat(ctx context.Context, payload StreamRequest, onEvent func(Event) error) error {
	if onEvent == nil {
		onEvent = func(Event) error { return nil }
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return apperr.ErrAIInvalidOutput.WithCause(err)
	}

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/internal/v1/chat/stream",
		bytes.NewReader(body),
	)
	if err != nil {
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	if err := privacy.Attach(request); err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("X-Internal-Key", c.secret)
	request.Header.Set("X-Request-ID", payload.RequestID)

	start := time.Now()
	response, err := c.http.Do(request)
	if err != nil {
		c.logUpstream("/internal/v1/chat/stream", payload.RequestID, start, 0, err)
		if errors.Is(err, context.Canceled) {
			return err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return apperr.ErrAIUpstreamTimeout.WithCause(err)
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return apperr.ErrAIUpstreamTimeout.WithCause(err)
		}
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		mapped := mapHTTPError(response.StatusCode, raw)
		c.logUpstream("/internal/v1/chat/stream", payload.RequestID, start, response.StatusCode, mapped)
		return mapped
	}
	c.logUpstream("/internal/v1/chat/stream", payload.RequestID, start, response.StatusCode, nil)
	if contentType := response.Header.Get("Content-Type"); !strings.Contains(contentType, "text/event-stream") {
		return apperr.ErrAIInvalidOutput
	}

	if err := ParseSSE(ctx, response.Body, onEvent); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		var appErr *apperr.Error
		if errors.As(err, &appErr) {
			return appErr
		}
		return apperr.ErrAIInvalidOutput.WithCause(err)
	}
	return nil
}

func (c *Client) logUpstream(target, requestID string, start time.Time, status int, err error) {
	level := slog.LevelInfo
	if err != nil {
		level = slog.LevelWarn
	}
	attrs := []any{
		"target", target,
		"request_id", requestID,
		"duration_ms", time.Since(start).Milliseconds(),
		"status", status,
		"retries", 0,
	}
	if err != nil {
		attrs = append(attrs, "error_key", apperr.LogValue(err))
	}
	c.log.Log(context.Background(), level, "ai_upstream_call", attrs...)
}

func (c *Client) CloseIdleConnections() {
	if c == nil {
		return
	}
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
	if c.indexHTTP != nil {
		c.indexHTTP.CloseIdleConnections()
	}
}

func (c *Client) GenerateTitle(ctx context.Context, payload TitleRequest) (string, error) {
	var response struct {
		Title string `json:"title"`
	}
	if err := c.postJSON(ctx, "/internal/v1/chat/title", payload.RequestID, payload, &response); err != nil {
		return "", err
	}
	return response.Title, nil
}

func (c *Client) Summarize(ctx context.Context, payload SummaryRequest) (string, error) {
	var response struct {
		Summary string `json:"summary"`
	}
	if err := c.postJSON(ctx, "/internal/v1/chat/summary", payload.RequestID, payload, &response); err != nil {
		return "", err
	}
	return response.Summary, nil
}

func (c *Client) IndexKnowledge(ctx context.Context, payload KnowledgeIndexRequest) (int, error) {
	var response struct {
		ChunkCount int `json:"chunk_count"`
	}
	if err := c.postJSONWithHTTP(
		ctx,
		c.indexHTTP,
		"/internal/v1/knowledge/index",
		payload.RequestID,
		payload,
		&response,
	); err != nil {
		return 0, err
	}
	return response.ChunkCount, nil
}

func (c *Client) ValidateDocument(
	ctx context.Context,
	filename, mimeType string,
	data []byte,
) error {
	requestID := uuid.NewString()
	payload := struct {
		RequestID     string `json:"request_id"`
		Filename      string `json:"filename"`
		MimeType      string `json:"mime_type"`
		ContentBase64 string `json:"content_base64"`
	}{
		RequestID:     requestID,
		Filename:      filename,
		MimeType:      mimeType,
		ContentBase64: base64.StdEncoding.EncodeToString(data),
	}
	var response struct {
		Valid  bool   `json:"valid"`
		Reason string `json:"reason"`
	}
	if err := c.postJSONWithHTTP(
		ctx,
		c.indexHTTP,
		"/internal/v1/knowledge/validate-document",
		requestID,
		payload,
		&response,
	); err != nil {
		return err
	}
	if !response.Valid {
		return fmt.Errorf("document validation failed: %s", response.Reason)
	}
	return nil
}

func (c *Client) RenderSticker(
	ctx context.Context,
	payload StickerRenderRequest,
) (*StickerRenderResult, error) {
	var response StickerRenderResult
	if err := c.postJSONWithHTTP(
		ctx,
		c.indexHTTP,
		"/internal/v1/imaging/sticker",
		payload.RequestID,
		payload,
		&response,
	); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) RecognizeFood(
	ctx context.Context,
	payload VisionRecognitionRequest,
) (*VisionRecognitionResult, error) {
	var response VisionRecognitionResult
	if err := c.postJSONWithHTTP(
		ctx,
		c.indexHTTP,
		"/internal/v1/vision/recognize",
		payload.RequestID,
		payload,
		&response,
	); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) SearchKnowledge(
	ctx context.Context,
	payload KnowledgeSearchRequest,
) (*KnowledgeSearchResult, error) {
	var response KnowledgeSearchResult
	if err := c.postJSON(
		ctx,
		"/internal/v1/knowledge/search",
		payload.RequestID,
		payload,
		&response,
	); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) GeneratePoseComment(
	ctx context.Context,
	payload PoseCommentRequest,
) (*PoseCommentResult, error) {
	var response PoseCommentResult
	if err := c.postJSON(
		ctx,
		"/internal/v1/pose/comment",
		payload.RequestID,
		payload,
		&response,
	); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) postJSON(ctx context.Context, path, requestID string, payload any, target any) error {
	return c.postJSONWithHTTP(ctx, c.http, path, requestID, payload, target)
}

func (c *Client) postJSONWithHTTP(
	ctx context.Context,
	httpClient *http.Client,
	path, requestID string,
	payload any,
	target any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return apperr.ErrAIInvalidOutput.WithCause(err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	if err := privacy.Attach(request); err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Internal-Key", c.secret)
	if requestID != "" {
		request.Header.Set("X-Request-ID", requestID)
	}

	start := time.Now()
	response, err := httpClient.Do(request)
	if err != nil {
		c.logUpstream(path, requestID, start, 0, err)
		if errors.Is(err, context.Canceled) {
			return err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return apperr.ErrAIUpstreamTimeout.WithCause(err)
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return apperr.ErrAIUpstreamTimeout.WithCause(err)
		}
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	defer response.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode != http.StatusOK {
		mapped := mapHTTPError(response.StatusCode, raw)
		c.logUpstream(path, requestID, start, response.StatusCode, mapped)
		return mapped
	}
	c.logUpstream(path, requestID, start, response.StatusCode, nil)
	var envelope struct {
		Code     int             `json:"code"`
		ErrorKey string          `json:"error_key"`
		Message  string          `json:"message"`
		Data     json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return apperr.ErrAIInvalidOutput.WithCause(err)
	}
	if envelope.Code != 0 {
		return mapCodeError(envelope.Code, envelope.ErrorKey, envelope.Message)
	}
	if target == nil {
		return nil
	}
	if err := json.Unmarshal(envelope.Data, target); err != nil {
		return apperr.ErrAIInvalidOutput.WithCause(err)
	}
	return nil
}

func (c *Client) DeleteThread(ctx context.Context, threadID, requestID string) error {
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodDelete,
		c.baseURL+"/internal/v1/threads/"+url.PathEscape(threadID),
		nil,
	)
	if err != nil {
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	request.Header.Set("X-Internal-Key", c.secret)
	if requestID != "" {
		request.Header.Set("X-Request-ID", requestID)
	}

	response, err := c.http.Do(request)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return apperr.ErrAIUpstreamTimeout.WithCause(err)
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return apperr.ErrAIUpstreamTimeout.WithCause(err)
		}
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNoContent || response.StatusCode == http.StatusNotFound {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	return mapHTTPError(response.StatusCode, raw)
}

func (c *Client) DeleteKnowledgeVectors(
	ctx context.Context,
	docID string,
	version *uint32,
	requestID string,
) error {
	target := c.baseURL + "/internal/v1/knowledge/documents/" + url.PathEscape(docID)
	if version != nil {
		target += fmt.Sprintf("?version=%d", *version)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, nil)
	if err != nil {
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	request.Header.Set("X-Internal-Key", c.secret)
	if requestID != "" {
		request.Header.Set("X-Request-ID", requestID)
	}
	response, err := c.indexHTTP.Do(request)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return apperr.ErrAIUpstreamTimeout.WithCause(err)
		}
		return apperr.ErrAIUpstreamError.WithCause(err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNoContent || response.StatusCode == http.StatusOK {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	return mapHTTPError(response.StatusCode, raw)
}

func mapHTTPError(status int, body []byte) error {
	var envelope struct {
		Code     int    `json:"code"`
		ErrorKey string `json:"error_key"`
		Message  string `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return apperr.ErrAIUpstreamError.WithCause(fmt.Errorf("status %d", status))
	}
	return mapCodeError(envelope.Code, envelope.ErrorKey, envelope.Message)
}

func mapCodeError(code int, errorKey, message string) error {
	switch code {
	case apperr.ErrAICapabilityNotAvailable.Code:
		return apperr.ErrAICapabilityNotAvailable
	case apperr.ErrAIUpstreamTimeout.Code:
		return apperr.ErrAIUpstreamTimeout
	case apperr.ErrAIUpstreamError.Code:
		return apperr.ErrAIUpstreamError
	case apperr.ErrAIInvalidOutput.Code:
		return apperr.ErrAIInvalidOutput
	case apperr.ErrAIConfigMissing.Code:
		return apperr.ErrAIConfigMissing
	case apperr.ErrAIRoutingFailed.Code:
		return apperr.ErrAIRoutingFailed
	case apperr.ErrAIEmbeddingFailed.Code:
		return apperr.ErrAIEmbeddingFailed
	case apperr.ErrAIRetrievalFailed.Code:
		return apperr.ErrAIRetrievalFailed
	case apperr.ErrAIIndexFailed.Code:
		return apperr.ErrAIIndexFailed
	case apperr.ErrAIVisionFailed.Code:
		return apperr.ErrAIVisionFailed
	case apperr.ErrAIVisionNoFood.Code:
		return apperr.ErrAIVisionNoFood
	case apperr.ErrAIStickerRenderFailed.Code:
		return apperr.ErrAIStickerRenderFailed
	case apperr.ErrAIImageInvalid.Code:
		return apperr.ErrAIImageInvalid
	default:
		return apperr.ErrAIUpstreamError.WithCause(
			fmt.Errorf("upstream code %d", code),
		)
	}
}
