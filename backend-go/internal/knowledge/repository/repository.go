package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/knowledge/model"
)

var (
	ErrDocumentNotFound = errors.New("knowledge document not found")
	ErrVersionNotFound  = errors.New("knowledge document version not found")
	ErrVersionNotReady  = errors.New("knowledge document version is not indexed")
	ErrTaskNotFound     = errors.New("knowledge index task not found")
	ErrTaskNotFailed    = errors.New("knowledge index task is not failed")
	ErrNoTask           = errors.New("no knowledge index task available")
)

type DocumentRecord struct {
	ID                   uint64    `gorm:"column:id"`
	DocID                string    `gorm:"column:doc_id"`
	Title                string    `gorm:"column:title"`
	SourceName           string    `gorm:"column:source_name"`
	Tags                 *string   `gorm:"column:tags"`
	Status               string    `gorm:"column:status"`
	CurrentVersion       uint32    `gorm:"column:current_version"`
	CurrentVersionStatus string    `gorm:"column:current_version_status"`
	PublishedVersion     *uint32   `gorm:"column:published_version"`
	CreatedAt            time.Time `gorm:"column:created_at"`
	UpdatedAt            time.Time `gorm:"column:updated_at"`
}

type PublishedDoc struct {
	DocID   string `json:"doc_id" gorm:"column:doc_id"`
	Title   string `json:"title" gorm:"column:title"`
	Version uint32 `json:"version" gorm:"column:version"`
}

type Repository interface {
	CreateDocument(ctx context.Context, document *model.Document, version *model.Version, task *model.Task) error
	CreateVersion(ctx context.Context, documentID uint64, version *model.Version, task *model.Task) error
	ListDocuments(ctx context.Context, status *string, keyword string, offset, limit int) ([]DocumentRecord, int64, error)
	FindDocument(ctx context.Context, id uint64) (*model.Document, error)
	FindVersion(ctx context.Context, docID string, version uint32) (*model.Version, error)
	ListVersions(ctx context.Context, documentID uint64) ([]model.Version, error)
	ListTasks(ctx context.Context, documentID uint64, limit int) ([]model.Task, error)
	ListTaskPage(ctx context.Context, documentID *uint64, status *string, offset, limit int) ([]model.Task, int64, error)
	ClaimTask(ctx context.Context, workerID string, now time.Time, lease time.Duration) (*model.Task, error)
	MarkTaskSucceeded(ctx context.Context, taskID uint64, docID string, version uint32, chunkCount uint32, now time.Time) error
	MarkTaskFailed(ctx context.Context, taskID uint64, docID string, version uint32, lastError string, retryAt *time.Time, now time.Time) error
	RenewLease(ctx context.Context, taskID uint64, workerID string, until time.Time) error
	PublishVersion(ctx context.Context, documentID uint64, version uint32) (*model.Document, *uint32, error)
	UnpublishDocument(ctx context.Context, documentID uint64) (*model.Document, *uint32, error)
	DeleteDocument(ctx context.Context, documentID uint64) (*model.Document, *uint32, error)
	RetryTask(ctx context.Context, taskID uint64) (*model.Task, error)
	PublishedState(ctx context.Context) (uint64, []PublishedDoc, error)
	BumpVersion(ctx context.Context) error
	IsFileReferenced(ctx context.Context, fileID uint64) (bool, error)
}

type gormRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) CreateDocument(ctx context.Context, document *model.Document, version *model.Version, task *model.Task) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(document).Error; err != nil {
			return err
		}
		version.DocumentID = document.ID
		version.DocID = document.DocID
		if err := tx.Create(version).Error; err != nil {
			return err
		}
		task.DocumentID = document.ID
		task.DocID = document.DocID
		task.DocVersion = version.Version
		return tx.Create(task).Error
	})
}

func (r *gormRepository) CreateVersion(ctx context.Context, documentID uint64, version *model.Version, task *model.Task) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var document model.Document
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", documentID).
			First(&document).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrDocumentNotFound
		}
		if err != nil {
			return err
		}
		if document.Status == model.DocumentStatusDeleted {
			return ErrDocumentNotFound
		}

		nextVersion := document.CurrentVersion + 1
		version.DocumentID = document.ID
		version.DocID = document.DocID
		version.Version = nextVersion
		if err := tx.Create(version).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Document{}).
			Where("id = ?", document.ID).
			Updates(map[string]any{
				"current_version": nextVersion,
				"updated_at":      time.Now(),
			}).Error; err != nil {
			return err
		}
		task.DocumentID = document.ID
		task.DocID = document.DocID
		task.DocVersion = nextVersion
		return tx.Create(task).Error
	})
}

func (r *gormRepository) ListDocuments(ctx context.Context, status *string, keyword string, offset, limit int) ([]DocumentRecord, int64, error) {
	query := r.db.WithContext(ctx).
		Table("knowledge_documents AS d").
		Joins("LEFT JOIN knowledge_document_versions AS v ON v.doc_id = d.doc_id AND v.version = d.current_version")
	if status != nil {
		query = query.Where("d.status = ?", *status)
	} else {
		query = query.Where("d.status <> ?", model.DocumentStatusDeleted)
	}
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("(d.title LIKE ? OR d.source_name LIKE ?)", like, like)
	}

	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []DocumentRecord
	if err := query.Session(&gorm.Session{}).
		Select("d.id, d.doc_id, d.title, d.source_name, d.tags, d.status, d.current_version, " +
			"d.published_version, d.created_at, d.updated_at, " +
			"COALESCE(v.status, '') AS current_version_status").
		Order("d.updated_at DESC, d.id DESC").
		Offset(offset).
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) FindDocument(ctx context.Context, id uint64) (*model.Document, error) {
	var document model.Document
	err := r.db.WithContext(ctx).First(&document, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDocumentNotFound
	}
	if err != nil {
		return nil, err
	}
	return &document, nil
}

func (r *gormRepository) FindVersion(ctx context.Context, docID string, version uint32) (*model.Version, error) {
	var record model.Version
	err := r.db.WithContext(ctx).
		Where("doc_id = ? AND version = ?", docID, version).
		First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrVersionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (r *gormRepository) ListVersions(ctx context.Context, documentID uint64) ([]model.Version, error) {
	var rows []model.Version
	err := r.db.WithContext(ctx).
		Where("document_id = ?", documentID).
		Order("version DESC").
		Find(&rows).Error
	return rows, err
}

func (r *gormRepository) ListTasks(ctx context.Context, documentID uint64, limit int) ([]model.Task, error) {
	var rows []model.Task
	err := r.db.WithContext(ctx).
		Where("document_id = ?", documentID).
		Order("id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (r *gormRepository) ListTaskPage(ctx context.Context, documentID *uint64, status *string, offset, limit int) ([]model.Task, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Task{})
	if documentID != nil {
		query = query.Where("document_id = ?", *documentID)
	}
	if status != nil {
		query = query.Where("status = ?", *status)
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Task
	if err := query.Session(&gorm.Session{}).
		Order("id DESC").
		Offset(offset).
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) ClaimTask(
	ctx context.Context,
	workerID string,
	now time.Time,
	lease time.Duration,
) (*model.Task, error) {
	var task model.Task
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where(
				"(status = ? AND next_attempt_at <= ?) OR "+
					"(status = ? AND lease_expires_at IS NOT NULL AND lease_expires_at < ?)",
				model.TaskStatusPending,
				now,
				model.TaskStatusProcessing,
				now,
			).
			Order("id ASC").
			Limit(1).
			Find(&task)
		if result.Error != nil {
			return result.Error
		}
		if task.ID == 0 {
			return ErrNoTask
		}

		leaseUntil := now.Add(lease)
		if err := tx.Model(&model.Task{}).
			Where("id = ?", task.ID).
			Updates(map[string]any{
				"status":           model.TaskStatusProcessing,
				"attempts":         gorm.Expr("attempts + 1"),
				"claimed_by":       workerID,
				"lease_expires_at": leaseUntil,
				"updated_at":       now,
			}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Version{}).
			Where("doc_id = ? AND version = ?", task.DocID, task.DocVersion).
			Updates(map[string]any{
				"status":     model.VersionStatusIndexing,
				"updated_at": now,
			}).Error; err != nil {
			return err
		}
		task.Status = model.TaskStatusProcessing
		task.Attempts++
		task.ClaimedBy = &workerID
		task.LeaseExpiresAt = &leaseUntil
		task.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *gormRepository) MarkTaskSucceeded(
	ctx context.Context,
	taskID uint64,
	docID string,
	version uint32,
	chunkCount uint32,
	now time.Time,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Task{}).
			Where("id = ?", taskID).
			Updates(map[string]any{
				"status":           model.TaskStatusSucceeded,
				"lease_expires_at": nil,
				"claimed_by":       nil,
				"last_error":       nil,
				"finished_at":      now,
				"updated_at":       now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrTaskNotFound
		}
		return tx.Model(&model.Version{}).
			Where("doc_id = ? AND version = ?", docID, version).
			Updates(map[string]any{
				"status":      model.VersionStatusIndexed,
				"chunk_count": chunkCount,
				"updated_at":  now,
			}).Error
	})
}

func (r *gormRepository) MarkTaskFailed(
	ctx context.Context,
	taskID uint64,
	docID string,
	version uint32,
	lastError string,
	retryAt *time.Time,
	now time.Time,
) error {
	if len(lastError) > 1000 {
		lastError = lastError[:1000]
	}
	status := model.TaskStatusFailed
	nextAttempt := now
	finishedAt := any(now)
	if retryAt != nil {
		status = model.TaskStatusPending
		nextAttempt = *retryAt
		finishedAt = nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Task{}).
			Where("id = ?", taskID).
			Updates(map[string]any{
				"status":           status,
				"next_attempt_at":  nextAttempt,
				"lease_expires_at": nil,
				"claimed_by":       nil,
				"last_error":       lastError,
				"finished_at":      finishedAt,
				"updated_at":       now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrTaskNotFound
		}
		return tx.Model(&model.Version{}).
			Where("doc_id = ? AND version = ?", docID, version).
			Updates(map[string]any{
				"status":     model.VersionStatusFailed,
				"updated_at": now,
			}).Error
	})
}

func (r *gormRepository) RenewLease(ctx context.Context, taskID uint64, workerID string, until time.Time) error {
	result := r.db.WithContext(ctx).
		Model(&model.Task{}).
		Where("id = ? AND status = ? AND claimed_by = ?", taskID, model.TaskStatusProcessing, workerID).
		Updates(map[string]any{
			"lease_expires_at": until,
			"updated_at":       time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrTaskNotFound
	}
	return nil
}

func (r *gormRepository) PublishVersion(ctx context.Context, documentID uint64, version uint32) (*model.Document, *uint32, error) {
	var document model.Document
	var previous *uint32
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", documentID).
			First(&document).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrDocumentNotFound
		}
		if err != nil {
			return err
		}
		if document.Status == model.DocumentStatusDeleted {
			return ErrDocumentNotFound
		}

		var record model.Version
		err = tx.Where("document_id = ? AND version = ?", documentID, version).
			First(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrVersionNotFound
		}
		if err != nil {
			return err
		}
		if record.Status != model.VersionStatusIndexed {
			return ErrVersionNotReady
		}
		if document.PublishedVersion != nil && *document.PublishedVersion == version {
			return nil
		}

		now := time.Now()
		previous = document.PublishedVersion
		if previous != nil && *previous != version {
			if err := tx.Model(&model.Version{}).
				Where("doc_id = ? AND version = ?", document.DocID, *previous).
				Updates(map[string]any{
					"status":     model.VersionStatusArchived,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&model.Version{}).
			Where("id = ?", record.ID).
			Updates(map[string]any{
				"published_at": now,
				"updated_at":   now,
			}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Document{}).
			Where("id = ?", document.ID).
			Updates(map[string]any{
				"status":            model.DocumentStatusPublished,
				"published_version": version,
				"updated_at":        now,
			}).Error; err != nil {
			return err
		}
		if err := bumpBaseVersion(tx, now); err != nil {
			return err
		}
		document.Status = model.DocumentStatusPublished
		document.PublishedVersion = &version
		document.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &document, previous, nil
}

func (r *gormRepository) UnpublishDocument(ctx context.Context, documentID uint64) (*model.Document, *uint32, error) {
	var document model.Document
	var previous *uint32
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", documentID).
			First(&document).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrDocumentNotFound
		}
		if err != nil {
			return err
		}
		if document.Status == model.DocumentStatusDeleted {
			return ErrDocumentNotFound
		}
		if document.PublishedVersion == nil {
			return nil
		}

		now := time.Now()
		previous = document.PublishedVersion
		if err := tx.Model(&model.Document{}).
			Where("id = ?", document.ID).
			Updates(map[string]any{
				"status":            model.DocumentStatusUnpublished,
				"published_version": nil,
				"updated_at":        now,
			}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Version{}).
			Where("doc_id = ?", document.DocID).
			Updates(map[string]any{
				"status":     model.VersionStatusArchived,
				"updated_at": now,
			}).Error; err != nil {
			return err
		}
		if err := bumpBaseVersion(tx, now); err != nil {
			return err
		}
		document.Status = model.DocumentStatusUnpublished
		document.PublishedVersion = nil
		document.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &document, previous, nil
}

func (r *gormRepository) DeleteDocument(ctx context.Context, documentID uint64) (*model.Document, *uint32, error) {
	var document model.Document
	var previous *uint32
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", documentID).
			First(&document).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrDocumentNotFound
		}
		if err != nil {
			return err
		}
		if document.Status == model.DocumentStatusDeleted {
			return ErrDocumentNotFound
		}

		now := time.Now()
		previous = document.PublishedVersion
		if err := tx.Model(&model.Document{}).
			Where("id = ?", document.ID).
			Updates(map[string]any{
				"status":            model.DocumentStatusDeleted,
				"published_version": nil,
				"updated_at":        now,
			}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Version{}).
			Where("doc_id = ?", document.DocID).
			Updates(map[string]any{
				"status":     model.VersionStatusArchived,
				"updated_at": now,
			}).Error; err != nil {
			return err
		}
		if err := bumpBaseVersion(tx, now); err != nil {
			return err
		}
		document.Status = model.DocumentStatusDeleted
		document.PublishedVersion = nil
		document.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &document, previous, nil
}

func (r *gormRepository) RetryTask(ctx context.Context, taskID uint64) (*model.Task, error) {
	var task model.Task
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", taskID).
			First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTaskNotFound
		}
		if err != nil {
			return err
		}
		if task.Status != model.TaskStatusFailed {
			return ErrTaskNotFailed
		}

		now := time.Now()
		if err := tx.Model(&model.Task{}).
			Where("id = ?", task.ID).
			Updates(map[string]any{
				"status":           model.TaskStatusPending,
				"attempts":         0,
				"next_attempt_at":  now,
				"lease_expires_at": nil,
				"claimed_by":       nil,
				"last_error":       nil,
				"finished_at":      nil,
				"updated_at":       now,
			}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Version{}).
			Where("doc_id = ? AND version = ?", task.DocID, task.DocVersion).
			Updates(map[string]any{
				"status":     model.VersionStatusPending,
				"updated_at": now,
			}).Error; err != nil {
			return err
		}
		task.Status = model.TaskStatusPending
		task.Attempts = 0
		task.NextAttemptAt = now
		task.LeaseExpiresAt = nil
		task.ClaimedBy = nil
		task.LastError = nil
		task.FinishedAt = nil
		task.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *gormRepository) PublishedState(ctx context.Context) (uint64, []PublishedDoc, error) {
	var state model.BaseState
	if err := r.db.WithContext(ctx).First(&state, 1).Error; err != nil {
		return 0, nil, err
	}
	var rows []PublishedDoc
	err := r.db.WithContext(ctx).
		Model(&model.Document{}).
		Select("doc_id, title, published_version AS version").
		Where("status = ? AND published_version IS NOT NULL", model.DocumentStatusPublished).
		Scan(&rows).Error
	return state.Version, rows, err
}

func (r *gormRepository) IsFileReferenced(ctx context.Context, fileID uint64) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Table("knowledge_document_versions AS v").
		Joins("JOIN knowledge_documents AS d ON d.id = v.document_id").
		Where("v.file_id = ? AND d.status <> ?", fileID, model.DocumentStatusDeleted).
		Count(&count).Error
	return count > 0, err
}

func (r *gormRepository) BumpVersion(ctx context.Context) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return bumpBaseVersion(tx, time.Now())
	})
}

func bumpBaseVersion(tx *gorm.DB, now time.Time) error {
	return tx.Model(&model.BaseState{}).
		Where("id = ?", 1).
		Updates(map[string]any{
			"version":    gorm.Expr("version + 1"),
			"updated_at": now,
		}).Error
}
