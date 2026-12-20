package repository

import (
	"context"
	"errors"
	"time"

	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/equipment/model"
)

var (
	ErrCategoryNotFound  = errors.New("equipment category not found")
	ErrCategoryNameTaken = errors.New("equipment category name taken")
	ErrCategoryInUse     = errors.New("equipment category in use")
	ErrEquipmentNotFound = errors.New("equipment not found")
)

type CategoryCount struct {
	ID             uint64 `gorm:"column:id"`
	Name           string `gorm:"column:name"`
	SortOrder      int    `gorm:"column:sort_order"`
	EquipmentCount int64  `gorm:"column:equipment_count"`
}

type EquipmentRecord struct {
	Guide          *string
	Exercises      []model.Exercise `gorm:"-"`
	ID             uint64           `gorm:"column:id"`
	CategoryID     uint64           `gorm:"column:category_id"`
	CategoryName   string           `gorm:"column:category_name"`
	Name           string           `gorm:"column:name"`
	Summary        string           `gorm:"column:summary"`
	ImageFileID    *uint64          `gorm:"column:image_file_id"`
	UsageSteps     *string          `gorm:"column:usage_steps"`
	TargetMuscles  *string          `gorm:"column:target_muscles"`
	CommonMistakes *string          `gorm:"column:common_mistakes"`
	Precautions    *string          `gorm:"column:precautions"`
	Status         string           `gorm:"column:status"`
	CreatedAt      time.Time        `gorm:"column:created_at"`
	UpdatedAt      time.Time        `gorm:"column:updated_at"`
}

type Repository interface {
	ListCategories(ctx context.Context, publishedOnly bool) ([]CategoryCount, error)
	FindCategory(ctx context.Context, id uint64) (*model.Category, error)
	CreateCategory(ctx context.Context, category *model.Category) error
	UpdateCategory(ctx context.Context, category *model.Category) error
	DeleteCategory(ctx context.Context, id uint64) error

	ListEquipment(ctx context.Context, status *string, filter model.Filter, offset, limit int) ([]EquipmentRecord, int64, error)
	Exercises(ctx context.Context, public bool) ([]model.Exercise, error)
	SaveExercise(ctx context.Context, x *model.Exercise) error
	Revision(ctx context.Context) (string, error)
	SharedImage(ctx context.Context, id, fileID uint64) (bool, error)
	FindEquipment(ctx context.Context, id uint64, publishedOnly bool) (*EquipmentRecord, error)
	CreateEquipment(ctx context.Context, equipment *model.Equipment) error
	UpdateEquipment(ctx context.Context, equipment *model.Equipment) error
	UpdateEquipmentStatus(ctx context.Context, id uint64, status string, clearImage bool) error
	DeleteEquipment(ctx context.Context, id uint64) error
	IsFileInPublishedEquipment(ctx context.Context, fileID uint64) (bool, error)
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) ListCategories(ctx context.Context, publishedOnly bool) ([]CategoryCount, error) {
	query := r.db.WithContext(ctx).
		Table("equipment_categories AS c").
		Select("c.id, c.name, c.sort_order, COUNT(e.id) AS equipment_count")
	if publishedOnly {
		query = query.Joins("LEFT JOIN equipment AS e ON e.category_id = c.id AND e.status = ?", model.StatusPublished)
	} else {
		query = query.Joins("LEFT JOIN equipment AS e ON e.category_id = c.id")
	}
	query = query.Group("c.id, c.name, c.sort_order").Order("c.sort_order ASC, c.id ASC")
	if publishedOnly {
		query = query.Having("COUNT(e.id) > 0")
	}
	var rows []CategoryCount
	err := query.Scan(&rows).Error
	return rows, err
}

func (r *gormRepository) FindCategory(ctx context.Context, id uint64) (*model.Category, error) {
	var category model.Category
	err := r.db.WithContext(ctx).First(&category, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCategoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return &category, nil
}

func (r *gormRepository) CreateCategory(ctx context.Context, category *model.Category) error {
	if err := r.db.WithContext(ctx).Create(category).Error; err != nil {
		return wrapCategoryDuplicate(err)
	}
	return nil
}

func (r *gormRepository) UpdateCategory(ctx context.Context, category *model.Category) error {
	var existing model.Category
	err := r.db.WithContext(ctx).Select("id").First(&existing, category.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrCategoryNotFound
	}
	if err != nil {
		return err
	}
	now := time.Now()
	err = r.change(ctx, func(tx *gorm.DB) error {
		return tx.Model(&model.Category{}).
			Where("id = ?", category.ID).
			Updates(map[string]any{
				"name":       category.Name,
				"sort_order": category.SortOrder,
				"updated_at": now,
			}).Error
	})
	if err != nil {
		return wrapCategoryDuplicate(err)
	}
	category.UpdatedAt = now
	return nil
}

func (r *gormRepository) DeleteCategory(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var category model.Category
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&category, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCategoryNotFound
		}
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.Equipment{}).Where("category_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrCategoryInUse
		}
		return tx.Delete(&model.Category{}, id).Error
	})
}

const equipmentSelect = "e.id, e.category_id, c.name AS category_name, e.name, e.summary, e.image_file_id, " +
	"e.guide, e.usage_steps, e.target_muscles, e.common_mistakes, e.precautions, e.status, e.created_at, e.updated_at"

func (r *gormRepository) ListEquipment(ctx context.Context, status *string, filter model.Filter, offset, limit int) ([]EquipmentRecord, int64, error) {
	query := r.db.WithContext(ctx).
		Table("equipment AS e").
		Joins("JOIN equipment_categories AS c ON c.id = e.category_id")
	if status != nil {
		query = query.Where("e.status = ?", *status)
	}
	query = filtered(query, filter)
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []EquipmentRecord
	if err := query.Session(&gorm.Session{}).
		Select(equipmentSelect).
		Order("e.id DESC").
		Offset(offset).
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, r.attach(ctx, rows, filter.Public)
}

func (r *gormRepository) FindEquipment(ctx context.Context, id uint64, publishedOnly bool) (*EquipmentRecord, error) {
	query := r.db.WithContext(ctx).
		Table("equipment AS e").
		Joins("JOIN equipment_categories AS c ON c.id = e.category_id").
		Select(equipmentSelect).
		Where("e.id = ?", id)
	if publishedOnly {
		query = query.Where("e.status = ?", model.StatusPublished)
	}
	var record EquipmentRecord
	if err := query.Scan(&record).Error; err != nil {
		return nil, err
	}
	if record.ID == 0 {
		return nil, ErrEquipmentNotFound
	}
	rows := []EquipmentRecord{record}
	if err := r.attach(ctx, rows, publishedOnly); err != nil {
		return nil, err
	}
	return &rows[0], nil
}

func (r *gormRepository) CreateEquipment(ctx context.Context, equipment *model.Equipment) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(equipment).Error; err != nil {
			return err
		}
		return link(tx, equipment)
	})
}

func (r *gormRepository) UpdateEquipment(ctx context.Context, equipment *model.Equipment) error {
	return r.change(ctx, func(tx *gorm.DB) error {
		updates := map[string]any{
			"category_id": equipment.CategoryID, "name": equipment.Name, "summary": equipment.Summary,
			"image_file_id": equipment.ImageFileID, "usage_steps": equipment.UsageSteps,
			"target_muscles": equipment.TargetMuscles, "common_mistakes": equipment.CommonMistakes,
			"precautions": equipment.Precautions, "updated_at": time.Now(),
		}
		if equipment.Guide != nil {
			updates["guide"] = equipment.Guide
		}
		if equipment.Status == model.StatusDraft {
			updates["status"] = equipment.Status
		}
		var existing model.Equipment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&existing, equipment.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrEquipmentNotFound
			}
			return err
		}
		if err := tx.Model(&existing).Updates(updates).Error; err != nil {
			return err
		}
		return link(tx, equipment)
	})
}

func (r *gormRepository) UpdateEquipmentStatus(
	ctx context.Context,
	id uint64,
	status string,
	clearImage bool,
) error {
	var existing model.Equipment
	err := r.db.WithContext(ctx).Select("id").First(&existing, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrEquipmentNotFound
	}
	if err != nil {
		return err
	}
	updates := map[string]any{"status": status, "updated_at": time.Now()}
	if clearImage {
		updates["image_file_id"] = nil
	}
	return r.change(ctx, func(tx *gorm.DB) error {
		return tx.Model(&model.Equipment{}).Where("id = ?", id).Updates(updates).Error
	})
}

func (r *gormRepository) DeleteEquipment(ctx context.Context, id uint64) error {
	return r.change(ctx, func(tx *gorm.DB) error {
		result := tx.Delete(&model.Equipment{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrEquipmentNotFound
		}
		return nil
	})
}

func (r *gormRepository) IsFileInPublishedEquipment(ctx context.Context, fileID uint64) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.Equipment{}).
		Where("("+imageCondition+") AND status = ?", fileID, fileID, model.StatusPublished).
		Count(&count).Error
	return count > 0, err
}

func wrapCategoryDuplicate(err error) error {
	var mysqlErr *gomysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return ErrCategoryNameTaken
	}
	return err
}
