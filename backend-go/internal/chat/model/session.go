package model

import "time"

type Session struct {
	ID                           uint64     `gorm:"column:id;primaryKey"`
	UserID                       uint64     `gorm:"column:user_id"`
	ThreadID                     string     `gorm:"column:thread_id"`
	Title                        string     `gorm:"column:title"`
	LastMessagePreview           *string    `gorm:"column:last_message_preview"`
	LastMessageAt                *time.Time `gorm:"column:last_message_at"`
	HistorySummary               *string    `gorm:"column:history_summary"`
	HistorySummaryUntilMessageID *uint64    `gorm:"column:history_summary_until_message_id"`
	HistorySummaryUpdatedAt      *time.Time `gorm:"column:history_summary_updated_at"`
	PinnedAt                     *time.Time `gorm:"column:pinned_at"`
	ArchivedAt                   *time.Time `gorm:"column:archived_at"`
	CreatedAt                    time.Time  `gorm:"column:created_at"`
	UpdatedAt                    time.Time  `gorm:"column:updated_at"`
}

func (Session) TableName() string { return "chat_sessions" }
