package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	auditmodel "lefit/backend/internal/audit/model"
)

type Entry struct {
	ActorUserID uint64
	Action      string
	TargetType  string
	TargetID    uint64
	Result      string
	Detail      *string
}

type Recorder interface {
	Record(ctx context.Context, entry Entry) error
}

type gormRecorder struct {
	db *gorm.DB
}

func New(db *gorm.DB) Recorder {
	return &gormRecorder{db: db}
}

func (r *gormRecorder) Record(ctx context.Context, entry Entry) error {
	return r.db.WithContext(ctx).Create(&auditmodel.AuditLog{
		ActorUserID: entry.ActorUserID,
		Action:      entry.Action,
		TargetType:  entry.TargetType,
		TargetID:    entry.TargetID,
		Result:      entry.Result,
		Detail:      entry.Detail,
		CreatedAt:   time.Now(),
	}).Error
}
