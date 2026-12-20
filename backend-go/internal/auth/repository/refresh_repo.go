package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/auth/model"
)

var (
	ErrNotFound       = errors.New("refresh token not found")
	ErrAlreadyRevoked = errors.New("refresh token already revoked")
)

type Repository interface {
	Create(ctx context.Context, token *model.RefreshToken) error
	FindByHash(ctx context.Context, hash string) (*model.RefreshToken, error)
	Rotate(ctx context.Context, oldID uint64, newToken *model.RefreshToken) error
	RevokeByID(ctx context.Context, id uint64, now time.Time) error
	RevokeAllForUser(ctx context.Context, userID uint64, now time.Time) error
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) Create(ctx context.Context, token *model.RefreshToken) error {
	return r.db.WithContext(ctx).Create(token).Error
}

func (r *gormRepository) FindByHash(ctx context.Context, hash string) (*model.RefreshToken, error) {
	var token model.RefreshToken
	err := r.db.WithContext(ctx).Where("token_hash = ?", hash).First(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *gormRepository) Rotate(ctx context.Context, oldID uint64, newToken *model.RefreshToken) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old model.RefreshToken
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, oldID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if old.RevokedAt != nil {
			return ErrAlreadyRevoked
		}
		if err := tx.Create(newToken).Error; err != nil {
			return err
		}
		result := tx.Model(&model.RefreshToken{}).
			Where("id = ? AND revoked_at IS NULL", oldID).
			Updates(map[string]any{
				"revoked_at":  newToken.CreatedAt,
				"replaced_by": newToken.ID,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrAlreadyRevoked
		}
		return nil
	})
}

func (r *gormRepository) RevokeByID(ctx context.Context, id uint64, now time.Time) error {
	return r.db.WithContext(ctx).
		Model(&model.RefreshToken{}).
		Where("id = ? AND revoked_at IS NULL", id).
		Update("revoked_at", now).Error
}

func (r *gormRepository) RevokeAllForUser(ctx context.Context, userID uint64, now time.Time) error {
	return r.db.WithContext(ctx).
		Model(&model.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now).Error
}
