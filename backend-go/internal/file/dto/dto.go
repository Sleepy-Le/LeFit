package dto

import "time"

type PresignRequest struct {
	Purpose     string `json:"purpose" binding:"required"`
	Filename    string `json:"filename" binding:"required"`
	SizeBytes   int64  `json:"size_bytes" binding:"required"`
	ContentType string `json:"content_type" binding:"required"`
}

type PresignView struct {
	FileID          uint64    `json:"file_id"`
	ObjectKey       string    `json:"object_key"`
	Endpoint        string    `json:"endpoint"`
	Bucket          string    `json:"bucket"`
	AccessKeyID     string    `json:"access_key_id"`
	AccessKeySecret string    `json:"access_key_secret"`
	SecurityToken   string    `json:"security_token"`
	Expiration      time.Time `json:"expiration"`
}

type ConfirmRequest struct {
	StickerStyle string `json:"sticker_style" binding:"omitempty,oneof=pixel cutout"`
}

type StickerView struct {
	FileID         uint64 `json:"file_id"`
	OriginalFileID uint64 `json:"original_file_id,omitempty"`
	Status         string `json:"status"`
	StickerStyle   string `json:"sticker_style"`
	StyleVersion   string `json:"style_version"`
	ErrorKey       string `json:"error_key"`
	LowConfidence  bool   `json:"low_confidence"`
}

type StickerEnsureRequest struct {
	OriginalFileID uint64 `json:"original_file_id" binding:"required,gt=0"`
	StickerStyle   string `json:"sticker_style" binding:"omitempty,oneof=pixel cutout"`
}

type ConfirmView struct {
	FileID    uint64       `json:"file_id"`
	Status    string       `json:"status"`
	MimeType  string       `json:"mime_type"`
	SizeBytes int64        `json:"size_bytes"`
	Width     int          `json:"width"`
	Height    int          `json:"height"`
	Sticker   *StickerView `json:"sticker,omitempty"`
}

type SignedURLView struct {
	URL       string `json:"url"`
	ExpiresIn int64  `json:"expires_in"`
}
