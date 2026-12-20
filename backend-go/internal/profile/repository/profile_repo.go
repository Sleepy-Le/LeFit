package repository

import (
	"context"
	"errors"
	"lefit/backend/internal/safety"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/profile/model"
)

var (
	ErrProfileNotFound   = errors.New("profile not found")
	ErrConditionNotFound = errors.New("condition not found")
)

func sameTarget(x, y *int) bool { return x == y || x != nil && y != nil && *x == *y }

type Repository interface {
	GetProfile(ctx context.Context, userID uint64) (*model.Profile, error)
	SaveProfile(ctx context.Context, profile *model.Profile) error
	UpdateInjuryStatus(ctx context.Context, userID uint64, status string) error
	AppendMetric(ctx context.Context, metric *model.BodyMetric, weightKg, bodyFatPct *float64) error
	ListMetrics(ctx context.Context, userID uint64, from, to *time.Time, offset, limit int) ([]model.BodyMetric, int64, error)
	ListConditions(ctx context.Context, userID uint64) ([]model.Condition, error)
	CountActiveConditions(ctx context.Context, userID uint64) (int64, error)
	CreateCondition(ctx context.Context, condition *model.Condition) error
	UpdateCondition(ctx context.Context, condition *model.Condition) error
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) GetProfile(ctx context.Context, userID uint64) (*model.Profile, error) {
	var profile model.Profile
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProfileNotFound
	}
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

func (r *gormRepository) SaveProfile(ctx context.Context, profile *model.Profile) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		var existing model.Profile
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", profile.UserID).
			First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			profile.InjuryStatus = model.InjuryUnconfirmed
			profile.CreatedAt = now
			profile.TargetOrigin = "manual"
			profile.UpdatedAt = now
			if err := tx.Create(profile).Error; err != nil {
				return err
			}
			weight := profile.CurrentWeightKg
			return tx.Create(&model.BodyMetric{
				UserID:     profile.UserID,
				WeightKg:   &weight,
				BodyFatPct: profile.BodyFatPct,
				RecordedAt: now,
				CreatedAt:  now,
			}).Error
		}
		if err != nil {
			return err
		}

		if profile.TargetMessageID != "" {
			var matched int
			if err := tx.Raw(`SELECT COUNT(*) FROM chat_messages WHERE user_id=? AND message_id=? AND role='assistant'
              AND status='completed' AND intent='nutrition' AND structured_result->>'$.review_version'=?
              AND structured_result->>'$.structured.plan.daily_calories_target_kcal'=?
              AND structured_result->>'$.structured.plan.daily_protein_target_g'=?`, profile.UserID, profile.TargetMessageID, safety.Version, profile.DailyCalorieTargetKcal, profile.DailyProteinTargetG).Scan(&matched).Error; err != nil {
				return err
			}
			if matched != 1 {
				return apperr.ErrInvalidInput
			}
			profile.TargetOrigin = "ai_generated"
		} else if sameTarget(existing.DailyCalorieTargetKcal, profile.DailyCalorieTargetKcal) && sameTarget(existing.DailyProteinTargetG, profile.DailyProteinTargetG) {
			profile.TargetOrigin, profile.TargetMessageID = existing.TargetOrigin, existing.TargetMessageID
		} else {
			profile.TargetOrigin = "manual"
			if existing.TargetMessageID != "" {
				profile.TargetOrigin = "user_corrected"
				profile.TargetMessageID = existing.TargetMessageID
			}
		}
		updates := map[string]any{"target_origin": profile.TargetOrigin, "target_message_id": profile.TargetMessageID,
			"gender":                    profile.Gender,
			"birth_year":                profile.BirthYear,
			"height_cm":                 profile.HeightCm,
			"current_weight_kg":         profile.CurrentWeightKg,
			"body_fat_pct":              profile.BodyFatPct,
			"target_weight_kg":          profile.TargetWeightKg,
			"experience_level":          profile.ExperienceLevel,
			"goal":                      profile.Goal,
			"weekly_training_days":      profile.WeeklyTrainingDays,
			"session_duration_min":      profile.SessionDurationMin,
			"available_equipment":       profile.AvailableEquipment,
			"daily_calorie_target_kcal": profile.DailyCalorieTargetKcal,
			"daily_protein_target_g":    profile.DailyProteinTargetG,
			"updated_at":                now,
		}
		result := tx.Model(&model.Profile{}).Where("user_id = ?", profile.UserID).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if shouldAppendMetric(&existing, profile) {
			weight := profile.CurrentWeightKg
			return tx.Create(&model.BodyMetric{
				UserID:     profile.UserID,
				WeightKg:   &weight,
				BodyFatPct: profile.BodyFatPct,
				RecordedAt: now,
				CreatedAt:  now,
			}).Error
		}
		return nil
	})
}

func shouldAppendMetric(existing, next *model.Profile) bool {
	if existing.CurrentWeightKg != next.CurrentWeightKg {
		return true
	}
	if next.BodyFatPct == nil {
		return false
	}
	return existing.BodyFatPct == nil || *existing.BodyFatPct != *next.BodyFatPct
}

func (r *gormRepository) UpdateInjuryStatus(ctx context.Context, userID uint64, status string) error {
	var profile model.Profile
	err := r.db.WithContext(ctx).Select("user_id").Where("user_id = ?", userID).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrProfileNotFound
	}
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).
		Model(&model.Profile{}).
		Where("user_id = ?", userID).
		Updates(map[string]any{"injury_status": status, "updated_at": time.Now()}).Error
}

func (r *gormRepository) AppendMetric(ctx context.Context, metric *model.BodyMetric, weightKg, bodyFatPct *float64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(metric).Error; err != nil {
			return err
		}
		var profile model.Profile
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("user_id").
			Where("user_id = ?", metric.UserID).
			First(&profile).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProfileNotFound
		}
		if err != nil {
			return err
		}
		updates := map[string]any{"updated_at": time.Now()}
		if weightKg != nil {
			updates["current_weight_kg"] = *weightKg
		}
		if bodyFatPct != nil {
			updates["body_fat_pct"] = *bodyFatPct
		}
		return tx.Model(&model.Profile{}).Where("user_id = ?", metric.UserID).Updates(updates).Error
	})
}

func (r *gormRepository) ListMetrics(ctx context.Context, userID uint64, from, to *time.Time, offset, limit int) ([]model.BodyMetric, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.BodyMetric{}).Where("user_id = ?", userID)
	if from != nil {
		query = query.Where("recorded_at >= ?", *from)
	}
	if to != nil {
		query = query.Where("recorded_at <= ?", *to)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.BodyMetric
	if err := query.Order("recorded_at DESC, id DESC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *gormRepository) ListConditions(ctx context.Context, userID uint64) ([]model.Condition, error) {
	var items []model.Condition
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("(status = 'active') DESC, id DESC").
		Find(&items).Error
	return items, err
}

func (r *gormRepository) CountActiveConditions(ctx context.Context, userID uint64) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).
		Model(&model.Condition{}).
		Where("user_id = ? AND status = ?", userID, model.ConditionActive).
		Count(&total).Error
	return total, err
}

func (r *gormRepository) CreateCondition(ctx context.Context, condition *model.Condition) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var profile model.Profile
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("user_id").
			Where("user_id = ?", condition.UserID).
			First(&profile).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProfileNotFound
		}
		if err != nil {
			return err
		}
		now := time.Now()
		condition.CreatedAt = now
		condition.UpdatedAt = now
		if err := tx.Create(condition).Error; err != nil {
			return err
		}
		return tx.Model(&model.Profile{}).
			Where("user_id = ?", condition.UserID).
			Updates(map[string]any{"injury_status": model.InjuryHasConditions, "updated_at": now}).Error
	})
}

func (r *gormRepository) UpdateCondition(ctx context.Context, condition *model.Condition) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.Condition
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ? AND user_id = ?", condition.ID, condition.UserID).
			First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrConditionNotFound
		}
		if err != nil {
			return err
		}
		now := time.Now()
		if err := tx.Model(&model.Condition{}).
			Where("id = ? AND user_id = ?", condition.ID, condition.UserID).
			Updates(map[string]any{
				"body_part":             condition.BodyPart,
				"description":           condition.Description,
				"status":                condition.Status,
				"restricted_movements":  condition.RestrictedMovements,
				"doctor_advice_summary": condition.DoctorAdviceSummary,
				"updated_at":            now,
			}).Error; err != nil {
			return err
		}
		condition.UpdatedAt = now
		return nil
	})
}
