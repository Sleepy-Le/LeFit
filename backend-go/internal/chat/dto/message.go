package dto

import (
	"encoding/json"
	"time"
)

type SourceView struct {
	SourceType  string   `json:"source_type"`
	SourceID    string   `json:"source_id"`
	DocID       *string  `json:"doc_id"`
	SectionPath *string  `json:"section_path"`
	Title       *string  `json:"title"`
	Snippet     *string  `json:"snippet"`
	URL         *string  `json:"url"`
	Score       *float64 `json:"score"`
}

type Basis struct {
	Record   string  `json:"record"`
	From     string  `json:"from"`
	To       string  `json:"to"`
	Summary  string  `json:"summary"`
	ReportID *uint64 `json:"report_id,omitempty"`
}
type Evidence struct {
	Kind    string   `json:"kind"`
	Items   []Basis  `json:"items"`
	Missing []string `json:"missing"`
}

type MessageView struct {
	Origin        string          `json:"origin,omitempty"`
	ReviewVersion string          `json:"review_version,omitempty"`
	Evidence      *Evidence       `json:"evidence,omitempty"`
	ID            uint64          `json:"id"`
	MessageID     string          `json:"message_id"`
	Role          string          `json:"role"`
	Content       string          `json:"content"`
	ImageFileID   *uint64         `json:"image_file_id"`
	Structured    json.RawMessage `json:"structured"`
	PlanID        *uint64         `json:"plan_id"`
	Status        string          `json:"status"`
	Intent        *string         `json:"intent"`
	ErrorKey      *string         `json:"error_key"`
	CreatedAt     time.Time       `json:"created_at"`
	CompletedAt   *time.Time      `json:"completed_at"`
	Sources       []SourceView    `json:"sources"`
}

type MessageList struct {
	Items        []MessageView `json:"items"`
	NextBeforeID *uint64       `json:"next_before_id"`
	HasMore      bool          `json:"has_more"`
}
