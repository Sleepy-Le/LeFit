package model

import "time"

const (
	ActionSquat  = "squat"
	ActionPushup = "pushup"
	ActionPlank  = "plank"

	ViewFront = "front"
	ViewSide  = "side"
	ViewTop   = "top"

	RuleStatusDraft     = "draft"
	RuleStatusPublished = "published"
	RuleStatusArchived  = "archived"

	SessionStatusActive   = "active"
	SessionStatusFinished = "finished"
	SessionStatusExpired  = "expired"

	DataStatusComplete = "complete"
	DataStatusDegraded = "degraded"

	SeverityLow    = "low"
	SeverityMedium = "medium"
	SeverityHigh   = "high"
)

type RuleConfig struct {
	ID          uint64     `gorm:"column:id;primaryKey"`
	ActionType  string     `gorm:"column:action_type"`
	Version     string     `gorm:"column:version"`
	ConfigJSON  string     `gorm:"column:config_json"`
	Status      string     `gorm:"column:status"`
	PublishedAt *time.Time `gorm:"column:published_at"`
	CreatedBy   *uint64    `gorm:"column:created_by"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
}

func (RuleConfig) TableName() string { return "pose_rule_configs" }

type Session struct {
	WorkoutID         *uint64
	MoveID            *uint64
	LastSeq           int        `gorm:"->"`
	ReportID          *uint64    `gorm:"->"`
	ID                uint64     `gorm:"column:id;primaryKey"`
	UserID            uint64     `gorm:"column:user_id"`
	ActionType        string     `gorm:"column:action_type"`
	ViewAngle         string     `gorm:"column:view_angle"`
	RuleVersion       string     `gorm:"column:rule_version"`
	StartedAt         time.Time  `gorm:"column:started_at"`
	EndedAt           *time.Time `gorm:"column:ended_at"`
	Status            string     `gorm:"column:status"`
	TotalReps         int        `gorm:"column:total_reps"`
	ValidDurationMS   int64      `gorm:"column:valid_duration_ms"`
	PlannedDurationMS *int       `gorm:"column:planned_duration_ms"`
	QualityScore      *float64   `gorm:"column:quality_score"`
	DataStatus        string     `gorm:"column:data_status"`
	CreatedAt         time.Time  `gorm:"column:created_at"`
	UpdatedAt         time.Time  `gorm:"column:updated_at"`
}

func (Session) TableName() string { return "pose_sessions" }

type SessionSet struct {
	ID         uint64    `gorm:"column:id;primaryKey"`
	SessionID  uint64    `gorm:"column:session_id"`
	SetIndex   int       `gorm:"column:set_index"`
	Reps       int       `gorm:"column:reps"`
	MinAngle   *float64  `gorm:"column:min_angle"`
	DurationMS int64     `gorm:"column:duration_ms"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (SessionSet) TableName() string { return "pose_session_sets" }

type RepEvent struct {
	ID         uint64    `gorm:"column:id;primaryKey"`
	SessionID  uint64    `gorm:"column:session_id"`
	SetIndex   int       `gorm:"column:set_index"`
	RepIndex   int       `gorm:"column:rep_index"`
	MinAngle   float64   `gorm:"column:min_angle"`
	DurationMS int64     `gorm:"column:duration_ms"`
	HitHigh    bool      `gorm:"column:hit_high"`
	IssueCodes string    `gorm:"column:issue_codes"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (RepEvent) TableName() string { return "pose_rep_events" }

type IssueEvent struct {
	ID             uint64    `gorm:"column:id;primaryKey"`
	SessionID      uint64    `gorm:"column:session_id"`
	Code           string    `gorm:"column:code"`
	Severity       string    `gorm:"column:severity"`
	StartedAtMS    int64     `gorm:"column:started_at_ms"`
	DurationFrames int       `gorm:"column:duration_frames"`
	SetIndex       int       `gorm:"column:set_index"`
	RepIndex       *int      `gorm:"column:rep_index"`
	CreatedAt      time.Time `gorm:"column:created_at"`
}

func (IssueEvent) TableName() string { return "pose_issue_events" }

type EventBatch struct {
	ID              uint64    `gorm:"column:id;primaryKey"`
	SessionID       uint64    `gorm:"column:session_id"`
	Seq             int       `gorm:"column:seq"`
	SetIndex        int       `gorm:"column:set_index"`
	PayloadSHA256   string    `gorm:"column:payload_sha256"`
	ValidDurationMS int64     `gorm:"column:valid_duration_ms"`
	RepCount        int       `gorm:"column:rep_count"`
	IssueCount      int       `gorm:"column:issue_count"`
	AbandonedCount  int       `gorm:"column:abandoned_count"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func (EventBatch) TableName() string { return "pose_event_batches" }

type Report struct {
	ID         uint64    `gorm:"column:id;primaryKey"`
	SessionID  uint64    `gorm:"column:session_id"`
	StatsJSON  string    `gorm:"column:stats_json"`
	AIComment  *string   `gorm:"column:ai_comment"`
	ModelName  *string   `gorm:"column:model_name"`
	DataStatus string    `gorm:"column:data_status"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (Report) TableName() string { return "pose_reports" }
