package repository

import (
	"context"
	"errors"
	"lefit/backend/internal/privacy"
	"time"

	"gorm.io/gorm"

	"lefit/backend/internal/chat/model"
)

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) CreateSession(ctx context.Context, session *model.Session) error {
	return r.db.WithContext(ctx).Create(session).Error
}

func (r *gormRepository) FindSession(ctx context.Context, userID, sessionID uint64) (*model.Session, error) {
	var session model.Session
	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", sessionID, userID).
		First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func (r *gormRepository) ListSessions(ctx context.Context, userID uint64, archived bool, offset, limit int) ([]model.Session, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Session{}).Where("user_id = ?", userID)
	if archived {
		query = query.Where("archived_at IS NOT NULL")
	} else {
		query = query.Where("archived_at IS NULL")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []model.Session
	if err := query.
		Order("pinned_at DESC, updated_at DESC, id DESC").
		Offset(offset).
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) UpdateSession(ctx context.Context, userID, sessionID uint64, updates map[string]any) error {
	var existing model.Session
	err := r.db.WithContext(ctx).
		Select("id").
		Where("id = ? AND user_id = ?", sessionID, userID).
		First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSessionNotFound
	}
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND user_id = ?", sessionID, userID).
		Scopes(privacy.Fence(ctx)).Updates(updates).Error
}

func (r *gormRepository) DeleteSession(ctx context.Context, userID, sessionID uint64) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", sessionID, userID).
		Delete(&model.Session{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (r *gormRepository) ListMessages(ctx context.Context, userID, sessionID uint64, beforeID *uint64, limit int) ([]model.Message, bool, error) {
	query := r.db.WithContext(ctx).
		Model(&model.Message{}).
		Where("session_id = ? AND user_id = ?", sessionID, userID)
	if beforeID != nil {
		query = query.Where("id < ?", *beforeID)
	}

	var rows []model.Message
	if err := query.Order("id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows, hasMore, nil
}

func (r *gormRepository) CreateMessagePair(ctx context.Context, userMessage, assistantMessage *model.Message) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(userMessage).Error; err != nil {
			return err
		}
		assistantMessage.ReplyToMessageID = &userMessage.ID
		return tx.Create(assistantMessage).Error
	})
}

func (r *gormRepository) FindMessageByMessageID(ctx context.Context, userID uint64, messageID string) (*model.Message, error) {
	var message model.Message
	err := r.db.WithContext(ctx).
		Where("message_id = ?", messageID).
		First(&message).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrMessageNotFound
	}
	if err != nil {
		return nil, err
	}
	return &message, nil
}

func (r *gormRepository) FindReply(ctx context.Context, userID, userMessageID uint64) (*model.Message, error) {
	var message model.Message
	err := r.db.WithContext(ctx).
		Where("reply_to_message_id = ? AND user_id = ? AND role = ?", userMessageID, userID, model.RoleAssistant).
		First(&message).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrMessageNotFound
	}
	if err != nil {
		return nil, err
	}
	return &message, nil
}

func (r *gormRepository) UpdateMessage(ctx context.Context, userID, messageID uint64, updates map[string]any) error {
	// A revoked stream still needs a terminal state. Persist no generated fields.
	if updates["error_key"] == "PRIVACY_CHANGED" {
		return r.db.WithContext(ctx).Model(&model.Message{}).Where("id=? AND user_id=?", messageID, userID).Updates(map[string]any{
			"status": model.MessageStatusFailed, "content": "", "error_key": "PRIVACY_CHANGED", "completed_at": updates["completed_at"],
		}).Error
	}
	var existing model.Message
	err := r.db.WithContext(ctx).
		Select("id").
		Where("id = ? AND user_id = ?", messageID, userID).
		First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrMessageNotFound
	}
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).
		Model(&model.Message{}).
		Where("id = ? AND user_id = ?", messageID, userID).
		Scopes(privacy.Fence(ctx)).Updates(updates).Error
}

func (r *gormRepository) ListContextMessages(ctx context.Context, userID, sessionID uint64, limit int) ([]model.Message, error) {
	var rows []model.Message
	err := r.db.WithContext(ctx).
		Where(
			"session_id = ? AND user_id = ? AND status IN ? AND content <> '' AND NOT (role='assistant' AND content LIKE '【个人记忆】%')",
			sessionID,
			userID,
			[]string{model.MessageStatusCompleted, model.MessageStatusCancelled},
		).
		Order("id DESC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows, nil
}

func (r *gormRepository) UpdateSessionAfterTurn(ctx context.Context, userID, sessionID uint64, preview string, title *string, at time.Time) error {
	updates := map[string]any{
		"last_message_preview": preview,
		"last_message_at":      at,
		"updated_at":           at,
	}
	if title != nil {
		updates["title"] = *title
	}
	result := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND user_id = ?", sessionID, userID).
		Scopes(privacy.Fence(ctx)).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (r *gormRepository) UpdateSessionSummary(ctx context.Context, userID, sessionID uint64, summary string, untilMessageID uint64, at time.Time) error {
	result := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND user_id = ?", sessionID, userID).
		Scopes(privacy.Fence(ctx)).Updates(map[string]any{
		"history_summary":                  summary,
		"history_summary_until_message_id": untilMessageID,
		"history_summary_updated_at":       at,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (r *gormRepository) ReplaceSources(ctx context.Context, messageID uint64, sources []model.Source) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("message_id = ?", messageID).Delete(&model.Source{}).Error; err != nil {
			return err
		}
		if len(sources) == 0 {
			return nil
		}
		for i := range sources {
			sources[i].MessageID = messageID
		}
		return tx.Create(&sources).Error
	})
}

func (r *gormRepository) ListSourcesByMessageIDs(ctx context.Context, messageIDs []uint64) (map[uint64][]model.Source, error) {
	result := make(map[uint64][]model.Source)
	if len(messageIDs) == 0 {
		return result, nil
	}
	var rows []model.Source
	if err := r.db.WithContext(ctx).
		Where("message_id IN ?", messageIDs).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		result[rows[i].MessageID] = append(result[rows[i].MessageID], rows[i])
	}
	return result, nil
}

func (r *gormRepository) MarkStaleStreamingFailed(ctx context.Context, before time.Time) (int64, error) {
	now := time.Now()
	result := r.db.WithContext(ctx).
		Model(&model.Message{}).
		Where("status = ? AND updated_at < ?", model.MessageStatusStreaming, before).
		Updates(map[string]any{
			"status":        model.MessageStatusFailed,
			"error_key":     "AI_UPSTREAM_ERROR",
			"error_message": "生成中断",
			"completed_at":  now,
			"updated_at":    now,
		})
	return result.RowsAffected, result.Error
}

// Re-read restrictions before releasing advice. No condition details leave MySQL.
func (r *gormRepository) Restricted(ctx context.Context, uid uint64) (bool, error) {
	var restricted bool
	err := r.db.WithContext(ctx).Raw(`SELECT EXISTS(SELECT 1 FROM user_conditions WHERE user_id=? AND status='active')
 OR EXISTS(SELECT 1 FROM user_profiles WHERE user_id=? AND injury_status='has_conditions')`, uid, uid).Scan(&restricted).Error
	return restricted, err
}
