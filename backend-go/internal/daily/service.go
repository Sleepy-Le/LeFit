package daily

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/memoryqueue"
	"lefit/backend/internal/profile/model"
)

var (
	zone     = time.FixedZone("Asia/Shanghai", 8*3600)
	conflict = &apperr.Error{Code: 2049, Key: "DAILY_STATE_CONFLICT", Message: "每日状态或饮食记录已变化，请重新加载后核对", HTTPStatus: 409}
)

type Service struct {
	db         *gorm.DB
	invalidate func(context.Context, uint64)
	now        func() time.Time
}
type privateLogger struct{ logger.Interface }

func (privateLogger) ParamsFilter(_ context.Context, query string, _ ...interface{}) (string, []interface{}) {
	return query, nil
}
func New(db *gorm.DB, invalidate func(context.Context, uint64)) *Service {
	return &Service{db.Session(&gorm.Session{Logger: privateLogger{db.Logger}}), invalidate, time.Now}
}

// Snapshot reuses the caller's transaction and business clock.
func Snapshot(tx *gorm.DB, uid uint64, date string, now time.Time) (View, error) {
	s := New(tx, nil)
	s.now = func() time.Time { return now }
	return s.Read(tx.Statement.Context, uid, date)
}

func baseline(tx *gorm.DB, uid uint64, date string) (Baseline, error) {
	var profile model.Profile
	p := Baseline{InjuryStatus: model.InjuryUnconfirmed}
	if err := tx.Select("user_id", "session_duration_min", "available_equipment", "injury_status").Where("user_id=?", uid).Find(&profile).Error; err != nil {
		return p, err
	}
	if profile.UserID != 0 {
		p.InjuryStatus = profile.InjuryStatus
		p.Minutes = profile.SessionDurationMin
		if profile.AvailableEquipment != nil {
			if err := json.Unmarshal([]byte(*profile.AvailableEquipment), &p.Equipment); err != nil {
				return p, err
			}
		}
	}
	if err := tx.Raw("SELECT COUNT(*) FROM user_conditions WHERE user_id=? AND status='active'", uid).Scan(&p.Active).Error; err != nil {
		return p, err
	}
	err := tx.Raw("SELECT EXISTS(SELECT 1 FROM training_plans WHERE user_id=? AND status='adopted' AND adopted_at<DATE_ADD(?,INTERVAL 1 DAY))", uid, date).Scan(&p.Adopted).Error
	return p, err
}

func (s *Service) date(raw string) (time.Time, error) {
	today := s.now().In(zone).Format(time.DateOnly)
	if raw == "" {
		raw = today
	}
	d, err := time.ParseInLocation(time.DateOnly, raw, zone)
	if err != nil || raw > today || raw < "1000-01-14" {
		return d, apperr.ErrInvalidInput
	}
	return d, nil
}
func (s *Service) Read(ctx context.Context, uid uint64, raw string) (View, error) {
	var v View
	end, err := s.date(raw)
	if err != nil {
		return v, err
	}
	day := func(delta int) string { return end.AddDate(0, 0, delta).Format(time.DateOnly) }
	v.Date = day(0)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var exists bool
		if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM users WHERE id=?)", uid).Scan(&exists).Error; err != nil {
			return err
		}
		if !exists {
			return apperr.ErrNotFound
		}
		p, err := baseline(tx, uid, v.Date)
		if err != nil {
			return err
		}
		v.Profile = p
		f, err := readFacts(tx, uid, day(-13), v.Date)
		if err != nil {
			return err
		}
		v.Survey = f.Surveys[v.Date]
		v.Survey.FoodVersion = foodVersion(f.Meals, v.Date)
		v.Day = f.window(v.Date, v.Date)
		v.Recent = f.window(day(-6), v.Date)
		v.Previous = f.window(day(-13), day(-7))
		v.Trend = compare(v.Recent.Food, v.Previous.Food)
		v.Decision = decide(v.Survey.Answers, p, v.Recent)
		v.Version = digest([]any{v.Date, p, f, ruleVersion})
		v.AsOf = s.now().In(zone)
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return v, err
}

func (s *Service) Save(ctx context.Context, uid uint64, date string, in Input) error {
	if _, err := s.date(date); err != nil || date == "" || !in.valid() {
		return apperr.ErrInvalidInput
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize first inserts as well as edits for one account.
		var id uint64
		if err := tx.Raw("SELECT id FROM users WHERE id=? FOR UPDATE", uid).Scan(&id).Error; err != nil {
			return err
		}
		if id == 0 {
			return apperr.ErrNotFound
		}
		var current uint64
		if err := tx.Raw("SELECT version FROM daily_states WHERE user_id=? AND state_date=?", uid, date).Scan(&current).Error; err != nil {
			return err
		}
		if current != in.Version {
			return conflict
		}
		if len(in.Equipment) > 0 {
			var count int64
			if err := tx.Table("equipment").Distinct("category_id").Where("category_id IN ? AND status='published'", in.Equipment).Count(&count).Error; err != nil {
				return err
			}
			if int(count) != len(in.Equipment) {
				return apperr.ErrInvalidInput
			}
		}
		token := ""
		if in.DietComplete != nil {
			meals, err := loadMeals(tx, uid, date, date)
			if err != nil {
				return err
			}
			token = foodVersion(meals, date)
			if in.FoodVersion != token {
				return conflict
			}
			if len(meals) == 0 {
				return apperr.ErrInvalidInput
			}
		}
		data, err := json.Marshal(in.Answers)
		if err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO daily_states(user_id,state_date,answers,diet_complete,food_version,version,updated_at)
  VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE answers=VALUES(answers),diet_complete=VALUES(diet_complete),
  food_version=VALUES(food_version),version=VALUES(version),updated_at=VALUES(updated_at)`,
			uid, date, string(data), in.DietComplete, token, current+1, s.now().In(zone)).Error; err != nil {
			return err
		}
		return memoryqueue.Invalidate(tx, uid, date)
	})
	if err == nil && s.invalidate != nil {
		s.invalidate(context.WithoutCancel(ctx), uid)
	}
	return err
}
