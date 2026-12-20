package repository

import (
	"context"
	"errors"
	"lefit/backend/internal/safety"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/plan/model"
)

var ErrStale = errors.New("unreviewed or expired plan")
var ErrPlanNotFound = errors.New("training plan not found")

type Summary struct {
	Count           int
	PlannedSessions int
	PlannedSets     int
	Latest          *model.Plan
}

type Repository interface {
	Create(ctx context.Context, plan *model.Plan) error
	FindByAssistantMessage(ctx context.Context, userID uint64, assistantMessageID string) (*model.Plan, error)
	FindByID(ctx context.Context, userID, id uint64) (*model.Plan, error)
	List(ctx context.Context, userID uint64, status *string, offset, limit int) ([]model.Plan, int64, error)
	Adopt(ctx context.Context, userID, id uint64, now time.Time) (*model.Plan, error)
	AdoptedSummary(ctx context.Context, userID uint64, since time.Time) (*Summary, error)
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) Create(ctx context.Context, plan *model.Plan) error {
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(plan).Error
}

func (r *gormRepository) FindByAssistantMessage(
	ctx context.Context,
	userID uint64,
	assistantMessageID string,
) (*model.Plan, error) {
	var plan model.Plan
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND assistant_message_id = ?", userID, assistantMessageID).
		First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPlanNotFound
	}
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *gormRepository) FindByID(ctx context.Context, userID, id uint64) (*model.Plan, error) {
	var plan model.Plan
	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPlanNotFound
	}
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *gormRepository) List(
	ctx context.Context,
	userID uint64,
	status *string,
	offset, limit int,
) ([]model.Plan, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Plan{}).Where("user_id = ?", userID)
	if status != nil {
		query = query.Where("status = ?", *status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Plan
	order := "created_at DESC, id DESC"
	if status != nil && *status == model.StatusAdopted {
		order = "adopted_at DESC, id DESC"
	}
	if err := query.Order(order).
		Offset(offset).
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *gormRepository) Adopt(
	ctx context.Context,
	userID, id uint64,
	now time.Time,
) (*model.Plan, error) {
	var plan model.Plan
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", id, userID).
			First(&plan).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPlanNotFound
		}
		if err != nil {
			return err
		}
		if plan.Status == model.StatusAdopted {
			return nil
		}
		// Lock the current profile and require the reviewed, completed parent turn.
		var count int
		err = tx.Raw(`SELECT COUNT(*) FROM user_profiles p JOIN chat_messages m ON m.user_id=p.user_id
         WHERE p.user_id=? AND p.injury_status='none' AND p.updated_at<=m.created_at
         AND m.message_id=? AND m.role='assistant' AND m.intent='training_plan' AND m.plan_id=?
         AND m.status='completed' AND m.structured_result->>'$.review_version'=?
         AND m.structured_result->>'$.origin'='ai_generated'
         AND NOT EXISTS(SELECT 1 FROM user_conditions WHERE user_id=p.user_id AND status='active')
         FOR UPDATE`, userID, plan.AssistantMessageID, id, safety.Version).Scan(&count).Error
		if err != nil {
			return err
		}
		if count != 1 || !safety.Approved([]byte(plan.PlanJSON)) {
			return ErrStale
		}
		if err := tx.Model(&model.Plan{}).
			Where("id = ? AND user_id = ?", id, userID).
			Updates(map[string]any{
				"status":     model.StatusAdopted,
				"adopted_at": now,
				"updated_at": now,
			}).Error; err != nil {
			return err
		}
		plan.Status = model.StatusAdopted
		plan.AdoptedAt = &now
		plan.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *gormRepository) AdoptedSummary(
	ctx context.Context,
	userID uint64,
	since time.Time,
) (*Summary, error) {
	var row struct {
		Count           int
		PlannedSessions int
		PlannedSets     int
	}
	err := r.db.WithContext(ctx).
		Model(&model.Plan{}).
		Select(
			"COUNT(*) AS count, "+
				"COALESCE(SUM(planned_sessions), 0) AS planned_sessions, "+
				"COALESCE(SUM(planned_sets), 0) AS planned_sets",
		).
		Where(
			"user_id = ? AND status = ? AND adopted_at >= ?",
			userID,
			model.StatusAdopted,
			since,
		).
		Scan(&row).Error
	if err != nil {
		return nil, err
	}
	summary := &Summary{
		Count:           row.Count,
		PlannedSessions: row.PlannedSessions,
		PlannedSets:     row.PlannedSets,
	}
	var latest model.Plan
	err = r.db.WithContext(ctx).
		Where("user_id = ? AND status = ?", userID, model.StatusAdopted).
		Order("adopted_at DESC, id DESC").
		First(&latest).Error
	if err == nil {
		summary.Latest = &latest
		return summary, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return summary, nil
}
