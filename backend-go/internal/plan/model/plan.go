package model

import "time"

const (
	StatusGenerated = "generated"
	StatusAdopted   = "adopted"
)

type Plan struct {
	ID                 uint64     `gorm:"column:id;primaryKey"`
	UserID             uint64     `gorm:"column:user_id"`
	AssistantMessageID string     `gorm:"column:assistant_message_id"`
	Goal               string     `gorm:"column:goal"`
	ExperienceLevel    string     `gorm:"column:experience_level"`
	WeeklyTrainingDays int        `gorm:"column:weekly_training_days"`
	SessionDurationMin int        `gorm:"column:session_duration_min"`
	CycleWeeks         int        `gorm:"column:cycle_weeks"`
	SplitType          string     `gorm:"column:split_type"`
	PlannedSessions    int        `gorm:"column:planned_sessions"`
	PlannedSets        int        `gorm:"column:planned_sets"`
	RuleVersion        *string    `gorm:"column:rule_version"`
	PlanJSON           string     `gorm:"column:plan_json;type:json"`
	Status             string     `gorm:"column:status"`
	AdoptedAt          *time.Time `gorm:"column:adopted_at"`
	CreatedAt          time.Time  `gorm:"column:created_at"`
	UpdatedAt          time.Time  `gorm:"column:updated_at"`
}

func (Plan) TableName() string { return "training_plans" }
