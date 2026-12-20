package model

import "time"

type RefreshToken struct {
	ID         uint64     `gorm:"primaryKey"`
	UserID     uint64     `gorm:"column:user_id"`
	TokenHash  string     `gorm:"column:token_hash"`
	ExpiresAt  time.Time  `gorm:"column:expires_at"`
	RevokedAt  *time.Time `gorm:"column:revoked_at"`
	ReplacedBy *uint64    `gorm:"column:replaced_by"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

func (RefreshToken) TableName() string { return "refresh_tokens" }
