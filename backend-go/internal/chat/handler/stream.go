package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/chat/dto"
	chatstream "lefit/backend/internal/chat/stream"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
)

const heartbeatInterval = 15 * time.Second

func (h *Handler) StreamMessage(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	sessionID, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.SendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}

	input, err := h.svc.PrepareStream(c.Request.Context(), userID, sessionID, response.RequestID(c), req)
	if err != nil {
		c.Error(err)
		return
	}
	defer input.Close()

	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(5*time.Minute + 15*time.Second))
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	writer := chatstream.New(c.Writer, c.Writer)
	ctx, cancel := context.WithCancel(c.Request.Context())
	done := make(chan struct{})
	var unregister func()
	if h.registry != nil {
		unregister = h.registry.Register(
			input.AssistantMessage.MessageID,
			sessionID,
			cancel,
			done,
		)
	}
	defer func() {
		writer.Close()
		cancel()
		close(done)
		if unregister != nil {
			unregister()
		}
	}()

	go chatstream.HeartbeatLoop(ctx, writer, cancel, done, heartbeatInterval)
	_ = h.svc.RunStream(ctx, input, writer.Event)
}
