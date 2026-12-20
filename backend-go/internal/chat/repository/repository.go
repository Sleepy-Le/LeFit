package repository

import (
	"context"
	"errors"
	"time"

	"lefit/backend/internal/chat/model"
)

var (
	ErrSessionNotFound = errors.New("chat session not found")
	ErrMessageNotFound = errors.New("chat message not found")
)

type Repository interface {
	Restricted(ctx context.Context, userID uint64) (bool, error)
	CreateSession(ctx context.Context, session *model.Session) error
	FindSession(ctx context.Context, userID, sessionID uint64) (*model.Session, error)
	ListSessions(ctx context.Context, userID uint64, archived bool, offset, limit int) ([]model.Session, int64, error)
	UpdateSession(ctx context.Context, userID, sessionID uint64, updates map[string]any) error
	DeleteSession(ctx context.Context, userID, sessionID uint64) error
	ListMessages(ctx context.Context, userID, sessionID uint64, beforeID *uint64, limit int) ([]model.Message, bool, error)

	CreateMessagePair(ctx context.Context, userMessage, assistantMessage *model.Message) error
	FindMessageByMessageID(ctx context.Context, userID uint64, messageID string) (*model.Message, error)
	FindReply(ctx context.Context, userID, userMessageID uint64) (*model.Message, error)
	UpdateMessage(ctx context.Context, userID, messageID uint64, updates map[string]any) error
	ListContextMessages(ctx context.Context, userID, sessionID uint64, limit int) ([]model.Message, error)
	UpdateSessionAfterTurn(ctx context.Context, userID, sessionID uint64, preview string, title *string, at time.Time) error
	UpdateSessionSummary(ctx context.Context, userID, sessionID uint64, summary string, untilMessageID uint64, at time.Time) error
	ReplaceSources(ctx context.Context, messageID uint64, sources []model.Source) error
	ListSourcesByMessageIDs(ctx context.Context, messageIDs []uint64) (map[uint64][]model.Source, error)
	MarkStaleStreamingFailed(ctx context.Context, before time.Time) (int64, error)
}
