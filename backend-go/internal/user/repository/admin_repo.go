package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	auditmodel "lefit/backend/internal/audit/model"
	usermodel "lefit/backend/internal/user/model"
)

var (
	ErrAdminUserNotFound  = errors.New("admin target user not found")
	ErrAdminTargetNotUser = errors.New("admin target is not a user")
)

type AdminUser struct {
	ID        uint64    `gorm:"column:id"`
	Username  string    `gorm:"column:username"`
	Email     string    `gorm:"column:email"`
	Status    int8      `gorm:"column:status"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

type AdminRepository interface {
	ListUsers(ctx context.Context, status *int8, keyword string, offset, limit int) ([]AdminUser, int64, error)
	SetStatusWithAudit(ctx context.Context, actorID, targetID uint64, status int8, action, detail string) (*AdminUser, error)
}

type adminRepository struct {
	db *gorm.DB
}

func NewAdmin(db *gorm.DB) AdminRepository {
	return &adminRepository{db: db}
}

func (r *adminRepository) baseQuery(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).
		Table("users").
		Joins("JOIN user_roles ON user_roles.user_id = users.id").
		Joins("JOIN roles ON roles.id = user_roles.role_id AND roles.code = 'USER'")
}

func (r *adminRepository) ListUsers(ctx context.Context, status *int8, keyword string, offset, limit int) ([]AdminUser, int64, error) {
	query := r.baseQuery(ctx)
	if status != nil {
		query = query.Where("users.status = ?", *status)
	}
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("(users.username LIKE ? OR users.email LIKE ?)", like, like)
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []AdminUser
	if err := query.Session(&gorm.Session{}).
		Select("users.id, users.username, users.email, users.status, users.created_at").
		Order("users.id DESC").
		Offset(offset).
		Limit(limit).
		Scan(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func (r *adminRepository) SetStatusWithAudit(ctx context.Context, actorID, targetID uint64, status int8, action, detail string) (*AdminUser, error) {
	var result *AdminUser
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user usermodel.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id, username, email, status, created_at").
			Where("id = ?", targetID).
			First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAdminUserNotFound
		}
		if err != nil {
			return err
		}
		var roleCount int64
		if err := tx.Table("user_roles").
			Joins("JOIN roles ON roles.id = user_roles.role_id AND roles.code = 'USER'").
			Where("user_roles.user_id = ?", targetID).
			Count(&roleCount).Error; err != nil {
			return err
		}
		if roleCount == 0 {
			return ErrAdminTargetNotUser
		}

		now := time.Now()
		if err := tx.Model(&usermodel.User{}).
			Where("id = ?", targetID).
			Updates(map[string]any{"status": status, "updated_at": now}).Error; err != nil {
			return err
		}
		if status == usermodel.StatusDisabled {
			if err := tx.Table("refresh_tokens").
				Where("user_id = ? AND revoked_at IS NULL", targetID).
				Update("revoked_at", now).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&auditmodel.AuditLog{
			ActorUserID: actorID,
			Action:      action,
			TargetType:  "user",
			TargetID:    targetID,
			Result:      "success",
			Detail:      &detail,
			CreatedAt:   now,
		}).Error; err != nil {
			return err
		}
		result = &AdminUser{
			ID:        user.ID,
			Username:  user.Username,
			Email:     user.Email,
			Status:    status,
			CreatedAt: user.CreatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
