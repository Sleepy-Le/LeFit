package workout

import (
	"context"
	"gorm.io/gorm"
	plan "lefit/backend/internal/plan/dto"
	profile "lefit/backend/internal/profile/dto"
	"math"
	"time"
)

type Week struct {
	From          string   `json:"from"`
	Sessions      int      `json:"sessions"`
	EffectiveSets int      `json:"effective_sets"`
	VolumeKg      *float64 `json:"volume_kg"`
}
type Overview struct {
	ActiveCycle  bool      `json:"active_cycle"`
	Current      *Summary  `json:"current"`
	LatestPlanID *uint64   `json:"latest_plan_id"`
	Items        []Summary `json:"items"`
	Weeks        []Week    `json:"weeks"`
}

func finished(tx *gorm.DB, uid uint64) *gorm.DB {
	return tx.Table("workouts").Where("user_id=? AND status='finished'", uid)
}
func (s *Service) Overview(ctx context.Context, uid uint64, date string) (Overview, error) {
	out := Overview{Items: []Summary{}, Weeks: []Week{}}
	today := s.clock()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return invalid
			}
			return finished(tx, uid).Where("training_date=?", date).Order("id DESC").Find(&out.Items).Error
		}
		var open Summary
		if err := tx.Table("workouts").Where("open_owner=?", uid).Find(&open).Error; err != nil {
			return err
		}
		if open.ID != 0 {
			out.Current = &open
		}
		if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM training_cycles WHERE active_owner=?)", uid).Scan(&out.ActiveCycle).Error; err != nil {
			return err
		}
		var id uint64
		if err := tx.Table("training_plans").Select("id").Where("user_id=? AND status='adopted'", uid).Order("adopted_at DESC,id DESC").Limit(1).Scan(&id).Error; err != nil {
			return err
		}
		if id > 0 {
			out.LatestPlanID = &id
		}
		if err := finished(tx, uid).Order("id DESC").Limit(20).Find(&out.Items).Error; err != nil {
			return err
		}
		start := today.AddDate(0, 0, -27)
		for i := 0; i < 4; i++ {
			out.Weeks = append(out.Weeks, Week{From: start.AddDate(0, 0, i*7).Format(time.DateOnly)})
		}
		var rows []Summary
		if err := finished(tx, uid).Select("training_date,effective_sets,volume_kg").Where("training_date BETWEEN ? AND ?", out.Weeks[0].From, today.Format(time.DateOnly)).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			for i := 3; i >= 0; i-- {
				w := &out.Weeks[i]
				if r.TrainingDate < w.From {
					continue
				}
				w.Sessions++
				w.EffectiveSets += r.EffectiveSets
				if r.VolumeKg != nil {
					if w.VolumeKg == nil {
						w.VolumeKg = new(float64)
					}
					*w.VolumeKg = math.Round((*w.VolumeKg+*r.VolumeKg)*100) / 100
				}
				break
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) ActualTraining(ctx context.Context, uid uint64) (plan.ActualTrainingView, error) {
	now := s.clock()
	var result struct {
		Sessions, Completed, Effective, Planned, Skipped int
		Elapsed                                          int64
		Volume                                           *float64
	}
	err := finished(s.db.WithContext(ctx), uid).Where("training_date BETWEEN ? AND ?", now.AddDate(0, 0, -27).Format(time.DateOnly), now.Format(time.DateOnly)).
		Select("COUNT(*) sessions,SUM(completed_sets) completed,SUM(effective_sets) effective,SUM(planned_sets) planned,SUM(skipped_sets) skipped,SUM(elapsed_seconds) elapsed,SUM(volume_kg) volume").Scan(&result).Error
	if err != nil {
		return plan.ActualTrainingView{}, err
	}
	if result.Sessions == 0 {
		return plan.ActualTrainingView{Reason: "NO_TRAINING_RECORDS"}, nil
	}
	return plan.ActualTrainingView{Available: true, Sessions: &result.Sessions, TotalSets: &result.Completed, EffectiveSets: &result.Effective, PlannedSets: &result.Planned, SkippedSets: &result.Skipped, ElapsedSeconds: &result.Elapsed, VolumeKg: result.Volume}, nil
}
func (s *Service) TrainingStats(ctx context.Context, uid uint64) (profile.AIWindowStats, error) {
	a, err := s.ActualTraining(ctx, uid)
	return profile.AIWindowStats{Available: a.Available, Reason: a.Reason, Recent4WSessions: a.Sessions, Recent4WSets: a.TotalSets}, err
}

type History struct {
	TrainingDate string `json:"training_date"`
	Move
}

func (s *Service) History(ctx context.Context, uid, moveID uint64) ([]History, error) {
	rows := []History{}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var m Move
		if err := tx.Table("workout_moves m").Select("m.*").Joins("JOIN workouts w ON w.id=m.workout_id").Where("m.id=? AND w.user_id=?", moveID, uid).Take(&m).Error; err != nil {
			return err
		}
		q := tx.Table("workout_moves m").Select("m.*,w.training_date").Joins("JOIN workouts w ON w.id=m.workout_id").
			Where("w.user_id=? AND w.status='finished' AND w.id<?", uid, m.WorkoutID).
			Where("EXISTS (SELECT 1 FROM workout_sets s WHERE s.move_id=m.id AND s.status='completed')")
		if m.ExerciseID != nil {
			q = q.Where("m.exercise_id=?", *m.ExerciseID)
		} else {
			q = q.Where("m.exercise_id IS NULL AND BINARY m.name=?", m.Name)
		}
		return q.Order("w.id DESC,m.id DESC").Limit(10).Preload("Sets", func(q *gorm.DB) *gorm.DB { return q.Where("status='completed'").Order("id") }).Find(&rows).Error
	})
	return rows, err
}
