package repository

import (
	"context"
	"errors"
	"lefit/backend/internal/privacy"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/file/model"
)

var ErrNotFound = errors.New("file not found")

type Repository interface {
	Create(ctx context.Context, file *model.File) error
	FindByID(ctx context.Context, id uint64) (*model.File, error)
	MarkReady(ctx context.Context, id uint64, objectKey string, sizeBytes int64, width, height int, confirmedAt time.Time) error
	MarkFailed(ctx context.Context, id uint64, errorKey string) error
	MarkExpired(ctx context.Context, id uint64) error
	ListPendingBefore(ctx context.Context, before time.Time, limit int) ([]model.File, error)
	SoftDelete(ctx context.Context, id uint64, deletedAt time.Time) error
	IsReferenced(ctx context.Context, id uint64) (bool, error)
	ListUnreferencedPrivateFiles(ctx context.Context, before time.Time, limit int) ([]model.File, error)

	CreateSticker(ctx context.Context, file *model.File) (*model.File, error)
	CountStickersCreatedSince(ctx context.Context, userID uint64, since time.Time) (int64, error)
	FindSticker(ctx context.Context, parentID uint64, style, styleVersion string) (*model.File, error)
	ClaimStickerTask(ctx context.Context, workerID string, now time.Time, lease time.Duration, maxPerUser int) (*model.File, error)
	MarkStickerReady(ctx context.Context, id uint64, sizeBytes int64, width, height int, sha256 string, lowConfidence bool, at time.Time) error
	MarkStickerFailed(ctx context.Context, id uint64, errorKey string) error
	ScheduleStickerRetry(ctx context.Context, id uint64, next time.Time) error
	ResetSticker(ctx context.Context, id uint64, now time.Time) error
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) Create(ctx context.Context, file *model.File) error {
	return r.db.WithContext(ctx).Create(file).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id uint64) (*model.File, error) {
	var file model.File
	err := r.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &file, nil
}

func (r *gormRepository) MarkReady(
	ctx context.Context, id uint64, objectKey string,
	sizeBytes int64,
	width, height int,
	confirmedAt time.Time,
) error {
	result := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where("id = ? AND deleted_at IS NULL AND status=?", id, model.StatusPending).
		Scopes(privacy.Fence(ctx)).Updates(map[string]any{
		"object_key":   objectKey,
		"status":       model.StatusReady,
		"error_key":    "",
		"size_bytes":   sizeBytes,
		"width":        width,
		"height":       height,
		"confirmed_at": confirmedAt,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *gormRepository) MarkFailed(ctx context.Context, id uint64, errorKey string) error {
	result := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{
			"status":    model.StatusFailed,
			"error_key": errorKey,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *gormRepository) MarkExpired(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).
		Model(&model.File{}).
		Where("id = ? AND status = ? AND deleted_at IS NULL", id, model.StatusPending).
		Updates(map[string]any{"status": model.StatusExpired}).Error
}

func (r *gormRepository) ListPendingBefore(
	ctx context.Context,
	before time.Time,
	limit int,
) ([]model.File, error) {
	var files []model.File
	err := r.db.WithContext(ctx).
		Where("status = ? AND deleted_at IS NULL AND created_at <= ?", model.StatusPending, before).
		Order("created_at ASC").
		Limit(limit).
		Find(&files).Error
	return files, err
}

func (r *gormRepository) SoftDelete(ctx context.Context, id uint64, deletedAt time.Time) error {
	result := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("deleted_at", deletedAt)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *gormRepository) CreateSticker(ctx context.Context, file *model.File) (*model.File, error) {
	result := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(file)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		return file, nil
	}
	style := ""
	if file.StickerStyle != nil {
		style = *file.StickerStyle
	}
	version := ""
	if file.StyleVersion != nil {
		version = *file.StyleVersion
	}
	return r.FindSticker(ctx, *file.ParentFileID, style, version)
}

func (r *gormRepository) CountStickersCreatedSince(
	ctx context.Context,
	userID uint64,
	since time.Time,
) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where(
			"owner_user_id = ? AND variant = ? AND deleted_at IS NULL AND created_at >= ?",
			userID, model.VariantSticker, since,
		).
		Count(&count).Error
	return count, err
}

func (r *gormRepository) FindSticker(
	ctx context.Context,
	parentID uint64,
	style, styleVersion string,
) (*model.File, error) {
	var file model.File
	err := r.db.WithContext(ctx).
		Where(
			"parent_file_id = ? AND variant = ? AND sticker_style = ? AND style_version = ? AND deleted_at IS NULL",
			parentID, model.VariantSticker, style, styleVersion,
		).
		First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &file, nil
}

func (r *gormRepository) ClaimStickerTask(
	ctx context.Context,
	workerID string,
	now time.Time,
	lease time.Duration,
	maxPerUser int,
) (*model.File, error) {
	var claimed *model.File
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := "variant = ? AND status = ? AND deleted_at IS NULL " +
			"AND (sticker_next_attempt_at IS NULL OR sticker_next_attempt_at <= ?) " +
			"AND (sticker_lease_expires_at IS NULL OR sticker_lease_expires_at <= ?)"
		args := []any{model.VariantSticker, model.StatusPending, now, now}
		if maxPerUser > 0 {
			query += " AND (SELECT COUNT(*) FROM files AS active " +
				"WHERE active.owner_user_id = files.owner_user_id " +
				"AND active.variant = ? AND active.deleted_at IS NULL " +
				"AND active.sticker_lease_expires_at > ?) < ?"
			args = append(args, model.VariantSticker, now, maxPerUser)
		}
		var file model.File
		result := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where(query, args...).
			Order("id ASC").
			Limit(1).
			Find(&file)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		leaseUntil := now.Add(lease)
		if err := tx.Model(&model.File{}).
			Where("id = ?", file.ID).
			Updates(map[string]any{
				"sticker_claimed_by":       workerID,
				"sticker_lease_expires_at": leaseUntil,
				"sticker_attempts":         gorm.Expr("sticker_attempts + 1"),
			}).Error; err != nil {
			return err
		}
		file.StickerClaimedBy = &workerID
		file.StickerLeaseExpires = &leaseUntil
		file.StickerAttempts++
		claimed = &file
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (r *gormRepository) MarkStickerReady(
	ctx context.Context,
	id uint64,
	sizeBytes int64,
	width, height int,
	sha256 string,
	lowConfidence bool,
	at time.Time,
) error {
	result := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where("id = ? AND variant = ? AND deleted_at IS NULL", id, model.VariantSticker).
		Scopes(privacy.Fence(ctx)).Updates(map[string]any{
		"status":                   model.StatusReady,
		"error_key":                "",
		"size_bytes":               sizeBytes,
		"width":                    width,
		"height":                   height,
		"sha256":                   sha256,
		"confirmed_at":             at,
		"sticker_lease_expires_at": nil,
		"sticker_claimed_by":       nil,
		"sticker_next_attempt_at":  nil,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *gormRepository) MarkStickerFailed(ctx context.Context, id uint64, errorKey string) error {
	result := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where("id = ? AND variant = ? AND deleted_at IS NULL", id, model.VariantSticker).
		Updates(map[string]any{
			"status":                   model.StatusFailed,
			"error_key":                errorKey,
			"sticker_lease_expires_at": nil,
			"sticker_claimed_by":       nil,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *gormRepository) ScheduleStickerRetry(
	ctx context.Context,
	id uint64,
	next time.Time,
) error {
	result := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where("id = ? AND variant = ? AND deleted_at IS NULL", id, model.VariantSticker).
		Updates(map[string]any{
			"status":                   model.StatusPending,
			"error_key":                "",
			"sticker_lease_expires_at": nil,
			"sticker_claimed_by":       nil,
			"sticker_next_attempt_at":  next,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *gormRepository) ResetSticker(ctx context.Context, id uint64, now time.Time) error {
	result := r.db.WithContext(ctx).
		Model(&model.File{}).
		Where(
			"id = ? AND variant = ? AND status = ? AND deleted_at IS NULL",
			id, model.VariantSticker, model.StatusFailed,
		).
		Updates(map[string]any{
			"status":                   model.StatusPending,
			"error_key":                "",
			"sticker_attempts":         0,
			"sticker_next_attempt_at":  now,
			"sticker_lease_expires_at": nil,
			"sticker_claimed_by":       nil,
			"confirmed_at":             nil,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *gormRepository) IsReferenced(ctx context.Context, id uint64) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Raw(`
		SELECT
			(SELECT COUNT(*) FROM chat_messages WHERE image_file_id = ?) +
			(SELECT COUNT(*) FROM food_checkins WHERE original_file_id = ?) +
			(SELECT COUNT(*) FROM food_checkin_items WHERE sticker_file_id = ?) +
			(SELECT COUNT(*) FROM journal_layers l JOIN files f ON f.id = ?
			 WHERE l.file_id = f.id OR l.file_id = f.parent_file_id) +
			(SELECT COUNT(*) FROM equipment WHERE image_file_id = ? OR JSON_CONTAINS(guide->'$.step_images', CAST(? AS JSON))) +
			(SELECT COUNT(*) FROM knowledge_document_versions WHERE file_id = ?)
		AS total`, id, id, id, id, id, id, id).Scan(&count).Error
	return count > 0, err
}

func (r *gormRepository) ListUnreferencedPrivateFiles(
	ctx context.Context,
	before time.Time,
	limit int,
) ([]model.File, error) {
	var files []model.File
	err := r.db.WithContext(ctx).Raw(`
		SELECT f.* FROM files f
		WHERE f.deleted_at IS NULL
		  AND f.status IN (?, ?)
		  AND f.purpose IN (?, ?, ?, ?)
		  AND f.created_at <= ?
		  AND NOT EXISTS (SELECT 1 FROM chat_messages m WHERE m.image_file_id = f.id)
		  AND NOT EXISTS (SELECT 1 FROM food_checkins c WHERE c.original_file_id = f.id)
		  AND NOT EXISTS (SELECT 1 FROM food_checkin_items i WHERE i.sticker_file_id = f.id)
		  AND NOT EXISTS (SELECT 1 FROM journal_layers l WHERE l.file_id = f.id OR l.file_id = f.parent_file_id)
		ORDER BY f.id ASC
		LIMIT ?`,
		model.StatusReady,
		model.StatusFailed,
		model.PurposeLifeImage, model.PurposeFoodImage,
		model.PurposeChatImage,
		model.PurposeFoodSticker,
		before,
		limit,
	).Scan(&files).Error
	return files, err
}
