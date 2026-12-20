package dto

import "time"

type SessionView struct {
	ID                 uint64     `json:"id"`
	Title              string     `json:"title"`
	LastMessagePreview *string    `json:"last_message_preview"`
	LastMessageAt      *time.Time `json:"last_message_at"`
	Pinned             bool       `json:"pinned"`
	Archived           bool       `json:"archived"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type SessionUpdateRequest struct {
	Title    *string `json:"title" validate:"omitempty,max=100"`
	Pinned   *bool   `json:"pinned"`
	Archived *bool   `json:"archived"`
}
