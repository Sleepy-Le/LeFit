package model

import "time"

type AuditLog struct {
	ID          uint64    `gorm:"column:id;primaryKey"`
	ActorUserID uint64    `gorm:"column:actor_user_id"`
	Action      string    `gorm:"column:action"`
	TargetType  string    `gorm:"column:target_type"`
	TargetID    uint64    `gorm:"column:target_id"`
	Result      string    `gorm:"column:result"`
	Detail      *string   `gorm:"column:detail;type:json"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (AuditLog) TableName() string { return "admin_audit_logs" }
