package model

import "time"

const (
	DocumentStatusDraft       = "draft"
	DocumentStatusPublished   = "published"
	DocumentStatusUnpublished = "unpublished"
	DocumentStatusDeleted     = "deleted"

	VersionStatusPending  = "pending"
	VersionStatusIndexing = "indexing"
	VersionStatusIndexed  = "indexed"
	VersionStatusFailed   = "failed"
	VersionStatusArchived = "archived"

	TaskStatusPending    = "pending"
	TaskStatusProcessing = "processing"
	TaskStatusSucceeded  = "succeeded"
	TaskStatusFailed     = "failed"
)

type Document struct {
	ID               uint64    `gorm:"column:id;primaryKey"`
	DocID            string    `gorm:"column:doc_id"`
	Title            string    `gorm:"column:title"`
	SourceName       string    `gorm:"column:source_name"`
	Tags             *string   `gorm:"column:tags"`
	Status           string    `gorm:"column:status"`
	CurrentVersion   uint32    `gorm:"column:current_version"`
	PublishedVersion *uint32   `gorm:"column:published_version"`
	CreatedBy        uint64    `gorm:"column:created_by"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
}

func (Document) TableName() string { return "knowledge_documents" }

type Version struct {
	ID          uint64     `gorm:"column:id;primaryKey"`
	DocumentID  uint64     `gorm:"column:document_id"`
	DocID       string     `gorm:"column:doc_id"`
	Version     uint32     `gorm:"column:version"`
	FileID      uint64     `gorm:"column:file_id"`
	Status      string     `gorm:"column:status"`
	ChunkCount  *uint32    `gorm:"column:chunk_count"`
	PublishedAt *time.Time `gorm:"column:published_at"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
}

func (Version) TableName() string { return "knowledge_document_versions" }

type Task struct {
	ID             uint64     `gorm:"column:id;primaryKey"`
	DocumentID     uint64     `gorm:"column:document_id"`
	DocID          string     `gorm:"column:doc_id"`
	DocVersion     uint32     `gorm:"column:doc_version"`
	Status         string     `gorm:"column:status"`
	Attempts       uint8      `gorm:"column:attempts"`
	MaxAttempts    uint8      `gorm:"column:max_attempts"`
	NextAttemptAt  time.Time  `gorm:"column:next_attempt_at"`
	LeaseExpiresAt *time.Time `gorm:"column:lease_expires_at"`
	ClaimedBy      *string    `gorm:"column:claimed_by"`
	LastError      *string    `gorm:"column:last_error"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
	FinishedAt     *time.Time `gorm:"column:finished_at"`
}

func (Task) TableName() string { return "knowledge_index_tasks" }

type BaseState struct {
	ID        uint8     `gorm:"column:id;primaryKey"`
	Version   uint64    `gorm:"column:version"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (BaseState) TableName() string { return "knowledge_base_state" }
