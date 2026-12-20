package repository

import (
	"context"
	"errors"
	"time"

	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/checkin/model"
	"lefit/backend/internal/memoryqueue"
)

var (
	ErrNotFound         = errors.New("checkin not found")
	ErrDuplicateRequest = errors.New("duplicate checkin request")
)

type LayoutUpdate struct {
	ItemID    uint64
	PositionX float64
	PositionY float64
	Scale     float64
	Rotation  float64
	ZIndex    int
}

type Preview struct {
	UserID, FileID uint64
	Session        string
	Revision       uint64
}

var ErrStale = errors.New("stale preview")

type Repository interface {
	BeginPreview(context.Context, Preview) error
	AdvancePreview(context.Context, Preview) error
	Edit(ctx context.Context, userID, id uint64, change func(*model.FoodCheckin) error) error
	Delete(ctx context.Context, userID, id uint64) error
	Create(ctx context.Context, checkin *model.FoodCheckin, items []model.FoodItem, preview *Preview) error
	FindByRequestID(ctx context.Context, userID uint64, requestID string) (*model.FoodCheckin, error)
	Get(ctx context.Context, userID, checkinID uint64) (*model.FoodCheckin, error)
	ListByDate(ctx context.Context, userID uint64, date string) ([]model.FoodCheckin, error)
	ListByDateRange(ctx context.Context, userID uint64, from, to string) ([]model.FoodCheckin, error)
	ListDates(ctx context.Context, userID uint64, to string, limit int) ([]string, error)
	UpdateLayout(ctx context.Context, userID, checkinID uint64, updates []LayoutUpdate, at time.Time) error
	AttachStickerToItems(ctx context.Context, userID, originalFileID, stickerID uint64, at time.Time) error
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) Create(
	ctx context.Context,
	checkin *model.FoodCheckin,
	items []model.FoodItem, preview *Preview,
) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if preview != nil {
			result := active(tx, *preview).Where("revision = ?", preview.Revision).Update("consumed", true)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrStale
			}
		}
		if err := tx.Create(checkin).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].CheckinID = checkin.ID
		}
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		checkin.Items = items
		return memoryqueue.Invalidate(tx, checkin.UserID, checkin.CheckinDate)
	})
	if isDuplicate(err) {
		return ErrDuplicateRequest
	}
	return err
}

func (r *gormRepository) FindByRequestID(
	ctx context.Context,
	userID uint64,
	requestID string,
) (*model.FoodCheckin, error) {
	var checkin model.FoodCheckin
	err := r.db.WithContext(ctx).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).
		Where("user_id = ? AND request_id = ?", userID, requestID).
		First(&checkin).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &checkin, nil
}

func (r *gormRepository) Get(
	ctx context.Context,
	userID, checkinID uint64,
) (*model.FoodCheckin, error) {
	var checkin model.FoodCheckin
	err := r.db.WithContext(ctx).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).
		Where("id = ? AND user_id = ?", checkinID, userID).
		First(&checkin).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &checkin, nil
}

func (r *gormRepository) ListByDate(
	ctx context.Context,
	userID uint64,
	date string,
) ([]model.FoodCheckin, error) {
	var rows []model.FoodCheckin
	err := r.db.WithContext(ctx).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).
		Where("user_id = ? AND checkin_date = ?", userID, date).
		Order("occurred_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

func (r *gormRepository) ListByDateRange(
	ctx context.Context,
	userID uint64,
	from, to string,
) ([]model.FoodCheckin, error) {
	var rows []model.FoodCheckin
	err := r.db.WithContext(ctx).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).
		Where("user_id = ? AND checkin_date BETWEEN ? AND ?", userID, from, to).
		Order("checkin_date ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

func (r *gormRepository) ListDates(
	ctx context.Context,
	userID uint64,
	to string,
	limit int,
) ([]string, error) {
	var rows []string
	err := r.db.WithContext(ctx).
		Model(&model.FoodCheckin{}).
		Where("user_id = ? AND checkin_date <= ?", userID, to).
		Distinct("checkin_date").
		Order("checkin_date DESC").
		Limit(limit).
		Pluck("checkin_date", &rows).Error
	return rows, err
}

func (r *gormRepository) UpdateLayout(
	ctx context.Context,
	userID, checkinID uint64,
	updates []LayoutUpdate,
	at time.Time,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.FoodCheckin{}).
			Where("id = ? AND user_id = ?", checkinID, userID).
			Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
		for _, update := range updates {
			result := tx.Model(&model.FoodItem{}).
				Where("id = ? AND checkin_id = ?", update.ItemID, checkinID).
				Updates(map[string]any{
					"position_x": update.PositionX,
					"position_y": update.PositionY,
					"scale":      update.Scale,
					"rotation":   update.Rotation,
					"z_index":    update.ZIndex,
					"updated_at": at,
				})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return ErrNotFound
			}
		}
		return nil
	})
}

func isDuplicate(err error) bool {
	var mysqlErr *gomysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func (r *gormRepository) AttachStickerToItems(
	ctx context.Context,
	userID, originalFileID, stickerID uint64,
	at time.Time,
) error {
	return r.db.WithContext(ctx).Exec(`
		UPDATE food_checkin_items i
		JOIN food_checkins c ON c.id = i.checkin_id
		SET i.sticker_file_id = ?, i.updated_at = ?
		WHERE c.user_id = ? AND c.original_file_id = ? AND i.sticker_file_id IS NULL`,
		stickerID, at, userID, originalFileID,
	).Error
}

func (r *gormRepository) BeginPreview(ctx context.Context, p Preview) error {
	return r.db.WithContext(ctx).Exec(`INSERT INTO food_previews(file_id,user_id,session_id) VALUES(?,?,?)
 ON DUPLICATE KEY UPDATE session_id=?,revision=0,consumed=FALSE`, p.FileID, p.UserID, p.Session, p.Session).Error
}

func active(db *gorm.DB, p Preview) *gorm.DB {
	return db.Table("food_previews").Where("file_id=? AND user_id=? AND session_id=? AND consumed=FALSE", p.FileID, p.UserID, p.Session)
}

func (r *gormRepository) AdvancePreview(ctx context.Context, p Preview) error {
	result := active(r.db.WithContext(ctx), p).Where("revision < ?", p.Revision).Update("revision", p.Revision)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrStale
	}
	return nil
}

func (r *gormRepository) Edit(ctx context.Context, userID, id uint64, change func(*model.FoodCheckin) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.FoodCheckin
		lock := clause.Locking{Strength: "UPDATE"}
		err := tx.Clauses(lock).Where("id=? AND user_id=?", id, userID).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := tx.Clauses(lock).Where("checkin_id=?", id).Order("id").Find(&row.Items).Error; err != nil {
			return err
		}
		oldDate := row.CheckinDate
		if err := change(&row); err != nil {
			return err
		}
		if len(oldDate) >= 10 && row.CheckinDate != oldDate[:10] {
			if err := tx.Exec("DELETE FROM journal_layers WHERE checkin_id=?", id).Error; err != nil {
				return err
			}
		}
		for i := range row.Items {
			if err := tx.Save(&row.Items[i]).Error; err != nil {
				return err
			}
		}
		if err := tx.Omit("Items").Save(&row).Error; err != nil {
			return err
		}
		return memoryqueue.Invalidate(tx, userID, oldDate, row.CheckinDate)
	})
}

func (r *gormRepository) Delete(ctx context.Context, userID, id uint64) error {
	// MySQL cascades item deletion in the same transaction.
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.FoodCheckin
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "checkin_date").Where("id=? AND user_id=?", id, userID).Find(&row).Error; err != nil {
			return err
		}
		if row.ID == 0 {
			return ErrNotFound
		}
		result := tx.Where("id=? AND user_id=?", id, userID).Delete(&model.FoodCheckin{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return memoryqueue.Invalidate(tx, userID, row.CheckinDate)
	})
}
