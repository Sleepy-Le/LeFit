package workout

import (
	"lefit/backend/internal/common/apperr"
	"math"
	"time"
)

type Summary struct {
	ID             uint64   `json:"id" gorm:"primaryKey"`
	Title          string   `json:"title"`
	TrainingDate   string   `json:"training_date"`
	Status         string   `json:"status"`
	PlannedSets    int      `json:"planned_sets"`
	CompletedSets  int      `json:"completed_sets"`
	EffectiveSets  int      `json:"effective_sets"`
	SkippedSets    int      `json:"skipped_sets"`
	VolumeKg       *float64 `json:"volume_kg"`
	ElapsedSeconds int64    `json:"elapsed_seconds"`
}

type Workout struct {
	Summary
	UserID      uint64     `json:"-"`
	StartKey    string     `json:"-"`
	PlanID      *uint64    `json:"plan_id"`
	PlanVersion *string    `json:"plan_version"`
	CycleWeek   *int       `json:"cycle_week"`
	DayIndex    *int       `json:"day_index"`
	StartedAt   time.Time  `json:"started_at"`
	PausedAt    *time.Time `json:"paused_at"`
	PausedMs    int64      `json:"paused_ms"`
	RestUntil   *time.Time `json:"rest_until"`
	EndedAt     *time.Time `json:"ended_at"`
	Version     uint64     `json:"version"`
	LastDigest  string     `json:"-"`
	Feedback    string     `json:"feedback"`
	Moves       []Move     `json:"moves" gorm:"foreignKey:WorkoutID"`
}

// Target is immutable even when the actual move or the number of sets changes.
type Target struct {
	Name              string  `json:"name"`
	ExerciseID        *uint64 `json:"exercise_id"`
	EquipmentID       *uint64 `json:"equipment_id"`
	EquipmentName     string  `json:"equipment_name"`
	Sets              int     `json:"sets"`
	Reps              *string `json:"reps"`
	DurationSeconds   *int    `json:"duration_seconds"`
	RPE               float64 `json:"rpe"`
	RestSeconds       int     `json:"rest_seconds"`
	ReplacedFrom      string  `json:"replaced_from,omitempty"`
	ReplacementReason string  `json:"replacement_reason,omitempty"`
}
type Move struct {
	ID                uint64  `json:"id"`
	WorkoutID         uint64  `json:"workout_id"`
	Target            *Target `json:"target" gorm:"serializer:json"`
	ExerciseID        *uint64 `json:"exercise_id"`
	Name              string  `json:"name"`
	EquipmentID       *uint64 `json:"equipment_id"`
	EquipmentName     string  `json:"equipment_name"`
	ReplacementReason string  `json:"replacement_reason"`
	RestSeconds       int     `json:"rest_seconds"`
	Sets              []Set   `json:"sets" gorm:"foreignKey:MoveID"`
}

func (Move) TableName() string { return "workout_moves" }

type Set struct {
	ID     uint64 `json:"id"`
	MoveID uint64 `json:"-"`
	Actual
	PoseSetIndex  *int    `json:"pose_set_index"`
	PoseSessionID *uint64 `json:"pose_session_id"`
}

func (Set) TableName() string { return "workout_sets" }

type Actual struct {
	Status          string   `json:"status"`
	WeightKg        *float64 `json:"weight_kg"`
	Reps            *int     `json:"reps"`
	DurationSeconds *int     `json:"duration_seconds"`
	RPE             *float64 `json:"rpe"`
	Warmup          bool     `json:"warmup"`
	Bodyweight      bool     `json:"bodyweight"`
}

func decimal(n *float64, min, max float64) bool {
	return n == nil || (*n >= min && *n <= max && math.Abs(*n*100-math.Round(*n*100)) < 1e-8)
}
func (a Actual) validate() error {
	if a.Status == "skipped" && a == (Actual{Status: "skipped"}) {
		return nil
	}
	if a.Status != "completed" || a.Reps == nil && a.DurationSeconds == nil ||
		(a.Reps != nil && (*a.Reps < 1 || *a.Reps > 10000)) ||
		(a.DurationSeconds != nil && (*a.DurationSeconds < 1 || *a.DurationSeconds > 86400)) ||
		!decimal(a.WeightKg, 0, 2000) || !decimal(a.RPE, 1, 10) || a.Bodyweight && a.WeightKg != nil {
		return apperr.ErrInvalidInput
	}
	return nil
}

func (w *Workout) recount() {
	w.PlannedSets, w.CompletedSets, w.SkippedSets, w.EffectiveSets, w.VolumeKg = 0, 0, 0, 0, nil
	var hundredths int64
	for _, m := range w.Moves {
		if m.Target != nil {
			w.PlannedSets += m.Target.Sets
		}
		for _, a := range m.Sets {
			if a.Status == "skipped" {
				w.SkippedSets++
			}
			if a.Status != "completed" {
				continue
			}
			w.CompletedSets++
			if a.Warmup {
				continue
			}
			w.EffectiveSets++
			if a.WeightKg != nil && a.Reps != nil && !a.Bodyweight && a.DurationSeconds == nil {
				hundredths += int64(math.Round(*a.WeightKg*100)) * int64(*a.Reps)
				v := float64(hundredths) / 100
				w.VolumeKg = &v
			}
		}
	}
}
