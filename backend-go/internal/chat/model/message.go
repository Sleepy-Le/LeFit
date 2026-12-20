package model

import "time"

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"

	MessageStatusStreaming = "streaming"
	MessageStatusCompleted = "completed"
	MessageStatusCancelled = "cancelled"
	MessageStatusFailed    = "failed"

	IntentGeneral       = "general"
	IntentTrainingPlan  = "training_plan"
	IntentNutrition     = "nutrition"
	IntentExerciseGuide = "exercise_guide"
	IntentRiskCheck     = "risk_check"
)

type Message struct {
	ID               uint64     `gorm:"column:id;primaryKey"`
	MessageID        string     `gorm:"column:message_id"`
	ReplyToMessageID *uint64    `gorm:"column:reply_to_message_id"`
	SessionID        uint64     `gorm:"column:session_id"`
	UserID           uint64     `gorm:"column:user_id"`
	Role             string     `gorm:"column:role"`
	Intent           *string    `gorm:"column:intent"`
	Content          string     `gorm:"column:content"`
	ImageFileID      *uint64    `gorm:"column:image_file_id"`
	StructuredResult *string    `gorm:"column:structured_result;type:json"`
	PlanID           *uint64    `gorm:"column:plan_id"`
	Status           string     `gorm:"column:status"`
	ErrorKey         *string    `gorm:"column:error_key"`
	ErrorMessage     *string    `gorm:"column:error_message"`
	RequestID        *string    `gorm:"column:request_id"`
	Model            *string    `gorm:"column:model"`
	InputTokens      *int       `gorm:"column:input_tokens"`
	OutputTokens     *int       `gorm:"column:output_tokens"`
	DurationMS       *int       `gorm:"column:duration_ms"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
	CompletedAt      *time.Time `gorm:"column:completed_at"`
}

func (Message) TableName() string { return "chat_messages" }
