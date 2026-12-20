package dto

import "time"

type DocumentView struct {
	ID                   uint64    `json:"id"`
	DocID                string    `json:"doc_id"`
	Title                string    `json:"title"`
	SourceName           string    `json:"source_name"`
	Tags                 *string   `json:"tags"`
	Status               string    `json:"status"`
	CurrentVersion       uint32    `json:"current_version"`
	CurrentVersionStatus string    `json:"current_version_status"`
	PublishedVersion     *uint32   `json:"published_version"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type VersionView struct {
	ID          uint64     `json:"id"`
	Version     uint32     `json:"version"`
	FileID      uint64     `json:"file_id"`
	Status      string     `json:"status"`
	ChunkCount  *uint32    `json:"chunk_count"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type TaskView struct {
	ID            uint64     `json:"id"`
	DocumentID    uint64     `json:"document_id"`
	DocVersion    uint32     `json:"doc_version"`
	Status        string     `json:"status"`
	Attempts      uint8      `json:"attempts"`
	MaxAttempts   uint8      `json:"max_attempts"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	LastError     *string    `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

type DocumentDetailView struct {
	DocumentView
	Versions []VersionView `json:"versions"`
	Tasks    []TaskView    `json:"tasks"`
}

type UploadMetadata struct {
	Title      string
	SourceName string
	Tags       string
}

type UploadDocumentRequest struct {
	FileID     uint64 `json:"file_id" binding:"required"`
	Title      string `json:"title" binding:"required"`
	SourceName string `json:"source_name"`
	Tags       string `json:"tags"`
}

type AddVersionRequest struct {
	FileID uint64 `json:"file_id" binding:"required"`
}
