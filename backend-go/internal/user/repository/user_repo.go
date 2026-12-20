package repository

import (
	"context"
	"errors"
	"fmt"

	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"lefit/backend/internal/terms"
	usermodel "lefit/backend/internal/user/model"
)

var ErrNotFound = errors.New("user not found")

type DuplicateError struct {
	Constraint string
}

func (e *DuplicateError) Error() string {
	return "duplicate user record: " + e.Constraint
}

type Repository interface {
	Pending(context.Context, uint64) (terms.Versions, error)
	CreateRegistered(ctx context.Context, user *usermodel.User, confirmations terms.Versions) error
	CreateWithRole(ctx context.Context, user *usermodel.User, roleCode string) error
	FindByUsernameOrEmail(ctx context.Context, identifier string) (*usermodel.User, error)
	FindByUsername(ctx context.Context, username string) (*usermodel.User, error)
	FindByID(ctx context.Context, id uint64) (*usermodel.User, error)
	AddRole(ctx context.Context, userID uint64, roleCode string) error
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) CreateWithRole(ctx context.Context, user *usermodel.User, roleCode string) error {
	return r.create(ctx, user, roleCode, nil)
}
func (r *gormRepository) CreateRegistered(ctx context.Context, user *usermodel.User, confirmations terms.Versions) error {
	if err := terms.Current().Check(confirmations); err != nil {
		return err
	}
	return r.create(ctx, user, "USER", confirmations)
}
func (r *gormRepository) create(ctx context.Context, user *usermodel.User, roleCode string, confirmations terms.Versions) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(user).Error; err != nil {
			return wrapDuplicate(err)
		}
		var role usermodel.Role
		if err := tx.Where("code = ?", roleCode).First(&role).Error; err != nil {
			return fmt.Errorf("load role %s: %w", roleCode, err)
		}
		if err := tx.Model(user).Association("Roles").Append(&role); err != nil {
			return fmt.Errorf("assign role %s: %w", roleCode, err)
		}
		user.Roles = []usermodel.Role{role}
		return terms.Save(tx, user.ID, confirmations)
	})
}

func (r *gormRepository) FindByUsernameOrEmail(ctx context.Context, identifier string) (*usermodel.User, error) {
	var user usermodel.User
	err := r.db.WithContext(ctx).
		Preload("Roles").
		Where("username = ? OR email = ?", identifier, identifier).
		First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *gormRepository) FindByUsername(ctx context.Context, username string) (*usermodel.User, error) {
	var user usermodel.User
	err := r.db.WithContext(ctx).Preload("Roles").Where("username = ?", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *gormRepository) FindByID(ctx context.Context, id uint64) (*usermodel.User, error) {
	var user usermodel.User
	err := r.db.WithContext(ctx).Preload("Roles").First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *gormRepository) AddRole(ctx context.Context, userID uint64, roleCode string) error {
	var role usermodel.Role
	if err := r.db.WithContext(ctx).Where("code = ?", roleCode).First(&role).Error; err != nil {
		return fmt.Errorf("load role %s: %w", roleCode, err)
	}
	return r.db.WithContext(ctx).
		Exec("INSERT IGNORE INTO user_roles (user_id, role_id) VALUES (?, ?)", userID, role.ID).
		Error
}

func (r *gormRepository) Pending(ctx context.Context, id uint64) (terms.Versions, error) {
	return terms.Pending(r.db.WithContext(ctx), id)
}

func wrapDuplicate(err error) error {
	var mysqlErr *gomysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return &DuplicateError{Constraint: mysqlErr.Message}
	}
	return err
}
