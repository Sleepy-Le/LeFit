package dto

import (
	"encoding/json"
	"time"
)

type PlanSummaryView struct {
	ID                 uint64     `json:"id"`
	Status             string     `json:"status"`
	Goal               string     `json:"goal"`
	ExperienceLevel    string     `json:"experience_level"`
	WeeklyTrainingDays int        `json:"weekly_training_days"`
	SessionDurationMin int        `json:"session_duration_min"`
	CycleWeeks         int        `json:"cycle_weeks"`
	SplitType          string     `json:"split_type"`
	PlannedSessions    int        `json:"planned_sessions"`
	PlannedSets        int        `json:"planned_sets"`
	RuleVersion        *string    `json:"rule_version"`
	AdoptedAt          *time.Time `json:"adopted_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

type PlanDetailView struct {
	PlanSummaryView
	PlanJSON json.RawMessage `json:"plan_json"`
}

type AdoptedPlanView struct {
	PlanID     uint64     `json:"plan_id"`
	Goal       string     `json:"goal"`
	CycleWeeks int        `json:"cycle_weeks"`
	SplitType  string     `json:"split_type"`
	AdoptedAt  *time.Time `json:"adopted_at"`
}

type AdoptedSummaryView struct {
	Count           int              `json:"count"`
	PlannedSessions int              `json:"planned_sessions"`
	PlannedSets     int              `json:"planned_sets"`
	Latest          *AdoptedPlanView `json:"latest"`
}

type TrainingSummaryView struct {
	UserID         uint64             `json:"user_id"`
	WindowDays     int                `json:"window_days"`
	ActualTraining ActualTrainingView `json:"actual_training"`
	Adopted        AdoptedSummaryView `json:"adopted_plans"`
}

type ActualTrainingView struct {
	PlannedSets    *int     `json:"planned_sets,omitempty"`
	EffectiveSets  *int     `json:"effective_sets,omitempty"`
	SkippedSets    *int     `json:"skipped_sets,omitempty"`
	ElapsedSeconds *int64   `json:"elapsed_seconds,omitempty"`
	VolumeKg       *float64 `json:"volume_kg"`
	Available      bool     `json:"available"`
	Reason         string   `json:"reason"`
	Sessions       *int     `json:"sessions"`
	TotalSets      *int     `json:"total_sets"`
}
