package model

import "time"

type File struct {
	ID                   uint64     `gorm:"column:id;primaryKey"`
	OwnerUserID          uint64     `gorm:"column:owner_user_id"`
	ParentFileID         *uint64    `gorm:"column:parent_file_id"`
	ObjectKey            string     `gorm:"column:object_key"`
	OriginalName         string     `gorm:"column:original_name"`
	MimeType             string     `gorm:"column:mime_type"`
	Kind                 string     `gorm:"column:kind"`
	Variant              string     `gorm:"column:variant"`
	Purpose              string     `gorm:"column:purpose"`
	StickerStyle         *string    `gorm:"column:sticker_style"`
	StyleVersion         *string    `gorm:"column:style_version"`
	SizeBytes            int64      `gorm:"column:size_bytes"`
	Sha256               *string    `gorm:"column:sha256"`
	StickerLowConfidence bool       `gorm:"column:sticker_low_confidence"`
	StickerAttempts      int        `gorm:"column:sticker_attempts"`
	StickerNextAttemptAt *time.Time `gorm:"column:sticker_next_attempt_at"`
	StickerLeaseExpires  *time.Time `gorm:"column:sticker_lease_expires_at"`
	StickerClaimedBy     *string    `gorm:"column:sticker_claimed_by"`
	Status               string     `gorm:"column:status"`
	ErrorKey             string     `gorm:"column:error_key"`
	Width                int        `gorm:"column:width"`
	Height               int        `gorm:"column:height"`
	ConfirmedAt          *time.Time `gorm:"column:confirmed_at"`
	CreatedAt            time.Time  `gorm:"column:created_at"`
	DeletedAt            *time.Time `gorm:"column:deleted_at"`
}

const (
	KindImage    = "image"
	KindDocument = "document"
)

const (
	VariantOriginal = "original"
	VariantSticker  = "sticker"

	PurposeEquipmentImage    = "equipment_image"
	PurposeLifeImage         = "life_image"
	PurposeFoodImage         = "food_image"
	PurposeChatImage         = "chat_image"
	PurposeKnowledgeDocument = "knowledge_document"
	PurposeFoodSticker       = "food_sticker"
	PurposeLegacy            = "legacy"

	StickerStylePixel  = "pixel"
	StickerStyleCutout = "cutout"
)

const (
	StatusPending = "pending"
	StatusReady   = "ready"
	StatusFailed  = "failed"
	StatusExpired = "expired"
)

func IsPrivateImagePurpose(purpose string) bool {
	switch purpose {
	case PurposeLifeImage, PurposeFoodImage, PurposeChatImage, PurposeFoodSticker:
		return true
	default:
		return false
	}
}

func (File) TableName() string { return "files" }
