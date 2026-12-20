package model

import "time"

type Source struct {
	ID          uint64    `gorm:"column:id;primaryKey"`
	MessageID   uint64    `gorm:"column:message_id"`
	SourceType  string    `gorm:"column:source_type"`
	SourceID    string    `gorm:"column:source_id"`
	DocID       *string   `gorm:"column:doc_id"`
	SectionPath *string   `gorm:"column:section_path"`
	Title       *string   `gorm:"column:title"`
	Snippet     *string   `gorm:"column:snippet"`
	URL         *string   `gorm:"column:url"`
	Score       *float64  `gorm:"column:score"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (Source) TableName() string { return "chat_message_sources" }
