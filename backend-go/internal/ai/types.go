package ai

import (
	"encoding/json"
	"time"
)

type HistoryMessage struct {
	MessageID string     `json:"message_id"`
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
}

type ResourceFacts struct {
	Kind    string `json:"kind"`
	ID      uint64 `json:"id"`
	Date    string `json:"date"`
	Summary string `json:"summary"`
}

type StreamRequest struct {
	Resource           *ResourceFacts   `json:"resource,omitempty"`
	RequestID          string           `json:"request_id"`
	UserID             uint64           `json:"user_id"`
	SessionID          uint64           `json:"session_id"`
	ThreadID           string           `json:"thread_id"`
	UserMessageID      string           `json:"user_message_id"`
	AssistantMessageID string           `json:"assistant_message_id"`
	Question           string           `json:"question"`
	EquipmentID        *uint64          `json:"equipment_id,omitempty"`
	ImageFileID        *uint64          `json:"image_file_id,omitempty"`
	HistorySummary     *string          `json:"history_summary,omitempty"`
	History            []HistoryMessage `json:"history"`
}

type TitleRequest struct {
	RequestID string `json:"request_id"`
	UserID    uint64 `json:"user_id"`
	SessionID uint64 `json:"session_id"`
	Question  string `json:"question"`
}

type SummaryRequest struct {
	RequestID       string           `json:"request_id"`
	UserID          uint64           `json:"user_id"`
	SessionID       uint64           `json:"session_id"`
	PreviousSummary *string          `json:"previous_summary,omitempty"`
	Messages        []HistoryMessage `json:"messages"`
}

type KnowledgeIndexRequest struct {
	RequestID   string `json:"request_id"`
	DocID       string `json:"doc_id"`
	DocVersion  uint32 `json:"doc_version"`
	FileID      uint64 `json:"file_id"`
	Title       string `json:"title"`
	SourceName  string `json:"source_name"`
	Tags        string `json:"tags"`
	PublishedAt int64  `json:"published_at"`
}

type StickerRenderRequest struct {
	RequestID      string `json:"request_id"`
	UserID         uint64 `json:"user_id"`
	SourceFileID   uint64 `json:"source_file_id"`
	StickerStyle   string `json:"sticker_style"`
	StyleVersion   string `json:"style_version"`
	TargetLongEdge int    `json:"target_long_edge"`
	MaxBytes       int    `json:"max_bytes"`
}

type StickerRenderResult struct {
	ImageBase64   string  `json:"image_base64"`
	MimeType      string  `json:"mime_type"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Sha256        string  `json:"sha256"`
	LowConfidence bool    `json:"low_confidence"`
	SubjectRatio  float64 `json:"subject_ratio"`
	StyleVersion  string  `json:"style_version"`
}

type VisionRecognitionRequest struct {
	RequestID string `json:"request_id"`
	UserID    uint64 `json:"user_id"`
	FileID    uint64 `json:"file_id"`
	MimeType  string `json:"mime_type"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Question  string `json:"question,omitempty"`
}

type VisionItem struct {
	ItemKey      string   `json:"item_key"`
	Name         string   `json:"name"`
	Category     string   `json:"category"`
	PortionValue *float64 `json:"portion_value"`
	PortionUnit  *string  `json:"portion_unit"`
	CaloriesMin  *int     `json:"calories_min"`
	CaloriesMax  *int     `json:"calories_max"`
	ProteinGMin  *float64 `json:"protein_g_min"`
	ProteinGMax  *float64 `json:"protein_g_max"`
	CarbsGMin    *float64 `json:"carbs_g_min"`
	CarbsGMax    *float64 `json:"carbs_g_max"`
	FatGMin      *float64 `json:"fat_g_min"`
	FatGMax      *float64 `json:"fat_g_max"`
	Confidence   *float64 `json:"confidence"`
	Basis        string   `json:"basis"`
	SourceType   string   `json:"source_type"`
	SourceRef    *string  `json:"source_ref"`
}

type VisionRecognitionResult struct {
	Items                 []VisionItem `json:"items"`
	TotalCaloriesMin      int          `json:"total_calories_min"`
	TotalCaloriesMax      int          `json:"total_calories_max"`
	ProteinGMin           *float64     `json:"protein_g_min"`
	ProteinGMax           *float64     `json:"protein_g_max"`
	CarbsGMin             *float64     `json:"carbs_g_min"`
	CarbsGMax             *float64     `json:"carbs_g_max"`
	FatGMin               *float64     `json:"fat_g_min"`
	FatGMax               *float64     `json:"fat_g_max"`
	Assumptions           []string     `json:"assumptions"`
	NeedsClarification    bool         `json:"needs_clarification"`
	ClarificationQuestion *string      `json:"clarification_question"`
	Model                 string       `json:"model"`
}

type Event struct {
	Name string
	Data json.RawMessage
}

type KnowledgeSearchRequest struct {
	RequestID string `json:"request_id"`
	Query     string `json:"query"`
	TopK      int    `json:"top_k,omitempty"`
}

type KnowledgeSearchItem struct {
	ChunkID     string  `json:"chunk_id"`
	DocID       string  `json:"doc_id"`
	DocVersion  int     `json:"doc_version"`
	Title       string  `json:"title"`
	SectionPath string  `json:"section_path"`
	SourceName  string  `json:"source_name"`
	Text        string  `json:"text"`
	Score       float64 `json:"score"`
}

type KnowledgeSearchResult struct {
	Items            []KnowledgeSearchItem `json:"items"`
	KnowledgeVersion int                   `json:"knowledge_version"`
}

type PoseActionPoint struct {
	Title       string `json:"title"`
	SectionPath string `json:"section_path"`
	Text        string `json:"text"`
}

type PoseCommentRequest struct {
	RequestID    string            `json:"request_id"`
	UserID       uint64            `json:"user_id"`
	ActionType   string            `json:"action_type"`
	ViewAngle    string            `json:"view_angle"`
	RuleVersion  string            `json:"rule_version"`
	Stats        json.RawMessage   `json:"stats"`
	Profile      json.RawMessage   `json:"profile"`
	ActionPoints []PoseActionPoint `json:"action_points"`
}

type PoseComment struct {
	Summary           string   `json:"summary"`
	MainIssues        []string `json:"main_issues"`
	Suggestions       []string `json:"suggestions"`
	NextSessionAdvice string   `json:"next_session_advice"`
}

type PoseCommentResult struct {
	Comment PoseComment `json:"comment"`
	Model   string      `json:"model"`
}
