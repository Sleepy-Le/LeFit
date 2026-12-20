package dto

import (
	"encoding/json"
	"time"
)

type SetupConfig struct {
	VisibilityMin float64 `json:"visibility_min"`
	HoldSeconds   float64 `json:"hold_seconds"`
	FrameMargin   float64 `json:"frame_margin"`
}

type CountingConfig struct {
	UpAngle           float64 `json:"up_angle"`
	DownAngle         float64 `json:"down_angle"`
	ConsecutiveFrames int     `json:"consecutive_frames"`
}

type HoldConfig struct {
	AngleDeviationDeg  float64 `json:"angle_deviation_deg"`
	StabilityWindowSec float64 `json:"stability_window_seconds"`
	InstabilityStd     float64 `json:"instability_std"`
	StartHoldSec       float64 `json:"start_hold_seconds"`
	PauseAfterSec      float64 `json:"pause_after_seconds"`
	EvaluateEverySec   float64 `json:"evaluate_every_seconds"`
}

type RuleEntry struct {
	Severity             string   `json:"severity"`
	Message              string   `json:"message"`
	Frames               *int     `json:"frames,omitempty"`
	Seconds              *float64 `json:"seconds,omitempty"`
	ThresholdRatio       *float64 `json:"threshold_ratio,omitempty"`
	ThresholdDeg         *float64 `json:"threshold_deg,omitempty"`
	MinAngleExclusive    *float64 `json:"min_angle_exclusive,omitempty"`
	MaxAngleInclusive    *float64 `json:"max_angle_inclusive,omitempty"`
	Direction            string   `json:"direction,omitempty"`
	WindowSeconds        *float64 `json:"window_seconds,omitempty"`
	ThresholdStd         *float64 `json:"threshold_std,omitempty"`
	EvaluateEverySeconds *float64 `json:"evaluate_every_seconds,omitempty"`
	UnsupportedViews     []string `json:"unsupported_views,omitempty"`
}

type RuleConfigPayload struct {
	SchemaVersion       int                  `json:"schema_version"`
	ActionType          string               `json:"action_type"`
	DisplayName         string               `json:"display_name"`
	View                RuleViewConfig       `json:"view"`
	Setup               SetupConfig          `json:"setup"`
	Counting            *CountingConfig      `json:"counting,omitempty"`
	DepthThresholdAngle *float64             `json:"depth_threshold_angle,omitempty"`
	AbandonAfterMS      *int                 `json:"abandon_after_ms,omitempty"`
	Hold                *HoldConfig          `json:"hold,omitempty"`
	Rules               map[string]RuleEntry `json:"rules"`
}

type RuleViewConfig struct {
	Recommended string `json:"recommended"`
	Hint        string `json:"hint"`
}

type RuleConfigView struct {
	ID          uint64            `json:"id"`
	ActionType  string            `json:"action_type"`
	Version     string            `json:"version"`
	Status      string            `json:"status"`
	PublishedAt *time.Time        `json:"published_at"`
	CreatedBy   *uint64           `json:"created_by"`
	CreatedAt   time.Time         `json:"created_at"`
	Config      RuleConfigPayload `json:"config"`
}

type RuleConfigCreateRequest struct {
	Version string          `json:"version" validate:"required,max=32"`
	Config  json.RawMessage `json:"config" validate:"required"`
}

type RuleConfigUpdateRequest struct {
	Config json.RawMessage `json:"config" validate:"required"`
}

type CreateSessionRequest struct {
	WorkoutID         *uint64 `json:"workout_id,omitempty"`
	MoveID            *uint64 `json:"move_id,omitempty"`
	ActionType        string  `json:"action_type" validate:"required,oneof=squat pushup plank"`
	ViewAngle         string  `json:"view_angle" validate:"required,oneof=front side top"`
	PlannedDurationMS *int    `json:"planned_duration_ms" validate:"omitempty,min=10000,max=600000"`
}

type SessionView struct {
	WorkoutID         *uint64           `json:"workout_id,omitempty"`
	MoveID            *uint64           `json:"move_id,omitempty"`
	LastSeq           int               `json:"last_seq"`
	ReportID          *uint64           `json:"report_id,omitempty"`
	ID                uint64            `json:"id"`
	ActionType        string            `json:"action_type"`
	ViewAngle         string            `json:"view_angle"`
	RuleVersion       string            `json:"rule_version"`
	StartedAt         time.Time         `json:"started_at"`
	EndedAt           *time.Time        `json:"ended_at"`
	Status            string            `json:"status"`
	TotalReps         int               `json:"total_reps"`
	ValidDurationMS   int64             `json:"valid_duration_ms"`
	PlannedDurationMS *int              `json:"planned_duration_ms"`
	QualityScore      *float64          `json:"quality_score"`
	DataStatus        string            `json:"data_status"`
	RuleConfig        RuleConfigPayload `json:"rule_config"`
}

type SessionEnvelope struct {
	Session SessionView `json:"session"`
}

type RepEventInput struct {
	RepIndex   int      `json:"rep_index" validate:"required,min=1"`
	MinAngle   float64  `json:"min_angle" validate:"min=0,max=180"`
	DurationMS int64    `json:"duration_ms" validate:"required,min=1"`
	HitHigh    bool     `json:"hit_high"`
	IssueCodes []string `json:"issue_codes" validate:"omitempty,max=50,dive,max=32"`
}

type IssueEventInput struct {
	Code           string `json:"code" validate:"required,max=32"`
	Severity       string `json:"severity" validate:"required,oneof=low medium high"`
	StartedAtMS    int64  `json:"started_at_ms" validate:"min=0"`
	DurationFrames int    `json:"duration_frames" validate:"min=0"`
	RepIndex       *int   `json:"rep_index" validate:"omitempty,min=1"`
}

type ReportEventsRequest struct {
	Seq             int               `json:"seq" validate:"required,min=1"`
	SetIndex        int               `json:"set_index" validate:"min=0"`
	Reps            []RepEventInput   `json:"reps" validate:"max=200,dive"`
	Issues          []IssueEventInput `json:"issues" validate:"max=200,dive"`
	ValidDurationMS int64             `json:"valid_duration_ms" validate:"min=0"`
	Abandoned       int               `json:"abandoned" validate:"min=0,max=200"`
}

type ReportEventsResponse struct {
	Accepted  bool `json:"accepted"`
	Duplicate bool `json:"duplicate"`
	Seq       int  `json:"seq"`
	LastSeq   int  `json:"last_seq"`
}

type ScoreBreakdown struct {
	ValidRepRate      *float64 `json:"valid_rep_rate,omitempty"`
	DepthRate         *float64 `json:"depth_rate,omitempty"`
	ValidDurationRate *float64 `json:"valid_duration_rate,omitempty"`
	PostureIssueCount int      `json:"posture_issue_count"`
	PostureScore      float64  `json:"posture_score"`
}

type ReportSet struct {
	ValidReps  int      `json:"valid_reps"`
	SetIndex   int      `json:"set_index"`
	Reps       int      `json:"reps"`
	MinAngle   *float64 `json:"min_angle"`
	DurationMS int64    `json:"duration_ms"`
}

type ReportIssue struct {
	Code              string  `json:"code"`
	Severity          string  `json:"severity"`
	Count             int     `json:"count"`
	Ratio             float64 `json:"ratio"`
	AvgDurationFrames float64 `json:"avg_duration_frames"`
}

type PoseComment struct {
	Summary           string   `json:"summary"`
	MainIssues        []string `json:"main_issues"`
	Suggestions       []string `json:"suggestions"`
	NextSessionAdvice string   `json:"next_session_advice"`
}

type ReportStats struct {
	GapReason         string          `json:"gap_reason,omitempty"`
	ValidReps         int             `json:"valid_reps"`
	ActionType        string          `json:"action_type"`
	ViewAngle         string          `json:"view_angle"`
	RuleVersion       string          `json:"rule_version"`
	StartedAt         time.Time       `json:"started_at"`
	EndedAt           time.Time       `json:"ended_at"`
	DurationMS        int64           `json:"duration_ms"`
	TotalReps         int             `json:"total_reps"`
	ValidDurationMS   int64           `json:"valid_duration_ms"`
	PlannedDurationMS *int            `json:"planned_duration_ms"`
	AbandonedCount    int             `json:"abandoned_count"`
	QualityScore      *float64        `json:"quality_score"`
	ScoreBreakdown    *ScoreBreakdown `json:"score_breakdown"`
	Sets              []ReportSet     `json:"sets"`
	Issues            []ReportIssue   `json:"issues"`
	DataStatus        string          `json:"data_status"`
}

type TrendPoint struct {
	StartedAt       time.Time `json:"started_at"`
	ValidReps       int       `json:"valid_reps"`
	ValidDurationMS int64     `json:"valid_duration_ms"`
}

type TimelineRep struct {
	SetIndex int `json:"set_index"`
	RepEventInput
}
type TimelineIssue struct {
	SetIndex int `json:"set_index"`
	IssueEventInput
}

type ReportView struct {
	WorkoutID   *uint64         `json:"workout_id,omitempty"`
	MoveID      *uint64         `json:"move_id,omitempty"`
	RepEvents   []TimelineRep   `json:"rep_events,omitempty"`
	IssueEvents []TimelineIssue `json:"issue_events,omitempty"`
	Trend       []TrendPoint    `json:"trend,omitempty"`
	ID          uint64          `json:"id"`
	SessionID   uint64          `json:"session_id"`
	CreatedAt   time.Time       `json:"created_at"`
	ReportStats
	AIComment *PoseComment `json:"ai_comment"`
	ModelName *string      `json:"model_name"`
}

type ReportSummary struct {
	ID           uint64    `json:"id"`
	SessionID    uint64    `json:"session_id"`
	ActionType   string    `json:"action_type"`
	ViewAngle    string    `json:"view_angle"`
	RuleVersion  string    `json:"rule_version"`
	StartedAt    time.Time `json:"started_at"`
	EndedAt      time.Time `json:"ended_at"`
	QualityScore *float64  `json:"quality_score"`
	DataStatus   string    `json:"data_status"`
	CreatedAt    time.Time `json:"created_at"`
}

type SessionSummary struct {
	ID              uint64     `json:"id"`
	ActionType      string     `json:"action_type"`
	ViewAngle       string     `json:"view_angle"`
	RuleVersion     string     `json:"rule_version"`
	StartedAt       time.Time  `json:"started_at"`
	EndedAt         *time.Time `json:"ended_at"`
	Status          string     `json:"status"`
	TotalReps       int        `json:"total_reps"`
	ValidDurationMS int64      `json:"valid_duration_ms"`
	QualityScore    *float64   `json:"quality_score"`
	DataStatus      string     `json:"data_status"`
}
