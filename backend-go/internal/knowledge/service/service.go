package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/pagination"
	"lefit/backend/internal/knowledge/dto"
	"lefit/backend/internal/knowledge/model"
	"lefit/backend/internal/knowledge/repository"
	"lefit/backend/internal/platform/lifecycle"
)

const detailTaskLimit = 20

type VectorCleaner interface {
	DeleteKnowledgeVectors(ctx context.Context, docID string, version *uint32, requestID string) error
}

type FileDeleter interface {
	DeleteSystem(ctx context.Context, fileID uint64) error
}

type Service struct {
	repo    repository.Repository
	cleaner VectorCleaner
	files   FileDeleter
	tracker *lifecycle.Tracker
	log     *slog.Logger
	now     func() time.Time
}

func New(repo repository.Repository, log *slog.Logger) *Service {
	return NewWithCleaner(repo, nil, log)
}

func NewWithCleaner(repo repository.Repository, cleaner VectorCleaner, log *slog.Logger) *Service {
	return NewWithServices(repo, cleaner, nil, log)
}

func NewWithServices(
	repo repository.Repository,
	cleaner VectorCleaner,
	files FileDeleter,
	log *slog.Logger,
) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:    repo,
		cleaner: cleaner,
		files:   files,
		tracker: lifecycle.NewTracker(),
		log:     log,
		now:     time.Now,
	}
}

func (s *Service) WithTracker(tracker *lifecycle.Tracker) *Service {
	if tracker != nil {
		s.tracker = tracker
	}
	return s
}

func (s *Service) CreateDocument(
	ctx context.Context,
	adminID uint64,
	meta dto.UploadMetadata,
	fileID uint64,
) (*dto.DocumentDetailView, error) {
	meta, err := validateMetadata(meta)
	if err != nil {
		return nil, err
	}
	if fileID == 0 {
		return nil, invalidField("file", "请选择要上传的文档")
	}
	now := s.now()
	document := &model.Document{
		DocID:          uuid.NewString(),
		Title:          meta.Title,
		SourceName:     meta.SourceName,
		Tags:           optionalString(meta.Tags),
		Status:         model.DocumentStatusDraft,
		CurrentVersion: 1,
		CreatedBy:      adminID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	version := &model.Version{
		FileID:    fileID,
		Version:   1,
		Status:    model.VersionStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	task := newTask(now)
	if err := s.repo.CreateDocument(ctx, document, version, task); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.GetDocument(ctx, document.ID)
}

func (s *Service) CreateVersion(ctx context.Context, documentID, fileID uint64) (*dto.DocumentDetailView, error) {
	if documentID == 0 {
		return nil, apperr.ErrKnowledgeDocumentNotFound
	}
	if fileID == 0 {
		return nil, invalidField("file", "请选择要上传的文档")
	}
	now := s.now()
	version := &model.Version{
		FileID:    fileID,
		Status:    model.VersionStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	task := newTask(now)
	if err := s.repo.CreateVersion(ctx, documentID, version, task); err != nil {
		if errors.Is(err, repository.ErrDocumentNotFound) {
			return nil, apperr.ErrKnowledgeDocumentNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return s.GetDocument(ctx, documentID)
}

func (s *Service) ListDocuments(
	ctx context.Context,
	status *string,
	keyword string,
	page, size int,
) (*pagination.Page[dto.DocumentView], error) {
	if status != nil && !validDocumentStatus(*status) {
		return nil, invalidField("status", "状态只能是 draft、published、unpublished 或 deleted")
	}
	page, size = pagination.Normalize(page, size)
	rows, total, err := s.repo.ListDocuments(ctx, status, keyword, (page-1)*size, size)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.DocumentView, 0, len(rows))
	for i := range rows {
		items = append(items, toDocumentView(&rows[i]))
	}
	return &pagination.Page[dto.DocumentView]{Page: page, Size: size, Total: total, Items: items}, nil
}

func (s *Service) GetDocument(ctx context.Context, id uint64) (*dto.DocumentDetailView, error) {
	document, err := s.repo.FindDocument(ctx, id)
	if errors.Is(err, repository.ErrDocumentNotFound) {
		return nil, apperr.ErrKnowledgeDocumentNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if document.Status == model.DocumentStatusDeleted {
		return nil, apperr.ErrKnowledgeDocumentNotFound
	}

	versions, err := s.repo.ListVersions(ctx, document.ID)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	tasks, err := s.repo.ListTasks(ctx, document.ID, detailTaskLimit)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	detail := &dto.DocumentDetailView{
		DocumentView: toDocumentModelView(document, currentVersionStatus(versions, document.CurrentVersion)),
		Versions:     make([]dto.VersionView, 0, len(versions)),
		Tasks:        make([]dto.TaskView, 0, len(tasks)),
	}
	for i := range versions {
		detail.Versions = append(detail.Versions, toVersionView(&versions[i]))
	}
	for i := range tasks {
		detail.Tasks = append(detail.Tasks, toTaskView(&tasks[i]))
	}
	return detail, nil
}

func (s *Service) PublishVersion(ctx context.Context, documentID uint64, version uint32) (*dto.DocumentDetailView, error) {
	if version == 0 {
		return nil, apperr.ErrKnowledgeVersionNotFound
	}
	document, previous, err := s.repo.PublishVersion(ctx, documentID, version)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrDocumentNotFound):
			return nil, apperr.ErrKnowledgeDocumentNotFound
		case errors.Is(err, repository.ErrVersionNotFound):
			return nil, apperr.ErrKnowledgeVersionNotFound
		case errors.Is(err, repository.ErrVersionNotReady):
			return nil, apperr.ErrKnowledgeVersionNotReady
		default:
			return nil, apperr.ErrInternal.WithCause(err)
		}
	}
	if previous != nil && *previous != version {
		s.cleanupVectors(document.DocID, previous)
	}
	return s.GetDocument(ctx, documentID)
}

func (s *Service) UnpublishDocument(ctx context.Context, documentID uint64) (*dto.DocumentDetailView, error) {
	document, _, err := s.repo.UnpublishDocument(ctx, documentID)
	if err != nil {
		if errors.Is(err, repository.ErrDocumentNotFound) {
			return nil, apperr.ErrKnowledgeDocumentNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.cleanupVectors(document.DocID, nil)
	return s.GetDocument(ctx, documentID)
}

func (s *Service) DeleteDocument(ctx context.Context, documentID uint64) error {
	document, _, err := s.repo.DeleteDocument(ctx, documentID)
	if err != nil {
		if errors.Is(err, repository.ErrDocumentNotFound) {
			return apperr.ErrKnowledgeDocumentNotFound
		}
		return apperr.ErrInternal.WithCause(err)
	}

	var cleanupErr error
	versions, err := s.repo.ListVersions(ctx, documentID)
	if err != nil {
		cleanupErr = errors.Join(cleanupErr, err)
		s.log.Warn(
			"list knowledge document files failed",
			"document_id", documentID,
			"error", apperr.LogValue(err),
		)
	}
	seen := make(map[uint64]struct{}, len(versions))
	for _, version := range versions {
		if version.FileID == 0 {
			continue
		}
		if _, ok := seen[version.FileID]; ok {
			continue
		}
		seen[version.FileID] = struct{}{}
		referenced, err := s.repo.IsFileReferenced(ctx, version.FileID)
		if err != nil {
			cleanupErr = errors.Join(cleanupErr, err)
			s.log.Warn(
				"check knowledge document file reference failed",
				"document_id", documentID,
				"file_id", version.FileID,
				"error", apperr.LogValue(err),
			)
			continue
		}
		if referenced || s.files == nil {
			continue
		}
		if err := s.files.DeleteSystem(ctx, version.FileID); err != nil {
			cleanupErr = errors.Join(cleanupErr, err)
			s.log.Error(
				"delete knowledge document file failed",
				"document_id", documentID,
				"file_id", version.FileID,
				"error", apperr.LogValue(err),
			)
		}
	}

	s.cleanupVectors(document.DocID, nil)
	if cleanupErr != nil {
		return apperr.ErrFileStorageUnavailable.WithCause(cleanupErr)
	}
	return nil
}

func (s *Service) cleanupVectors(docID string, version *uint32) {
	if s.cleaner == nil || docID == "" {
		return
	}
	s.tracker.Go(func(base context.Context) {
		ctx, cancel := context.WithTimeout(base, 30*time.Second)
		defer cancel()
		requestID := uuid.NewString()
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			err = s.cleaner.DeleteKnowledgeVectors(ctx, docID, version, requestID)
			if err == nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(attempt+1) * time.Second):
			}
		}
		s.log.Warn(
			"cleanup knowledge vectors failed",
			"doc_id", docID,
			"version", version,
			"request_id", requestID,
			"error", err,
		)
	})
}

func (s *Service) RetryTask(ctx context.Context, taskID uint64) (*dto.TaskView, error) {
	task, err := s.repo.RetryTask(ctx, taskID)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrTaskNotFound):
			return nil, apperr.ErrKnowledgeTaskNotFound
		case errors.Is(err, repository.ErrTaskNotFailed):
			return nil, apperr.ErrKnowledgeTaskNotFailed
		default:
			return nil, apperr.ErrInternal.WithCause(err)
		}
	}
	view := toTaskView(task)
	return &view, nil
}

func (s *Service) ListTasks(
	ctx context.Context,
	documentID *uint64,
	status *string,
	page, size int,
) (*pagination.Page[dto.TaskView], error) {
	if status != nil && !validTaskStatus(*status) {
		return nil, invalidField("status", "任务状态只能是 pending、processing、succeeded 或 failed")
	}
	page, size = pagination.Normalize(page, size)
	rows, total, err := s.repo.ListTaskPage(ctx, documentID, status, (page-1)*size, size)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.TaskView, 0, len(rows))
	for i := range rows {
		items = append(items, toTaskView(&rows[i]))
	}
	return &pagination.Page[dto.TaskView]{Page: page, Size: size, Total: total, Items: items}, nil
}

func newTask(now time.Time) *model.Task {
	return &model.Task{
		Status:        model.TaskStatusPending,
		Attempts:      0,
		MaxAttempts:   3,
		NextAttemptAt: now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func validateMetadata(meta dto.UploadMetadata) (dto.UploadMetadata, error) {
	meta.Title = strings.TrimSpace(meta.Title)
	meta.SourceName = strings.TrimSpace(meta.SourceName)
	meta.Tags = strings.TrimSpace(meta.Tags)
	if meta.Title == "" || utf8.RuneCountInString(meta.Title) > 255 {
		return meta, invalidField("title", "标题不能为空且不超过 255 个字符")
	}
	if meta.SourceName == "" || utf8.RuneCountInString(meta.SourceName) > 512 {
		return meta, invalidField("source_name", "来源名称不能为空且不超过 512 个字符")
	}
	if utf8.RuneCountInString(meta.Tags) > 512 {
		return meta, invalidField("tags", "标签不能超过 512 个字符")
	}
	return meta, nil
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func currentVersionStatus(versions []model.Version, version uint32) string {
	for i := range versions {
		if versions[i].Version == version {
			return versions[i].Status
		}
	}
	return ""
}

func validDocumentStatus(status string) bool {
	switch status {
	case model.DocumentStatusDraft, model.DocumentStatusPublished,
		model.DocumentStatusUnpublished, model.DocumentStatusDeleted:
		return true
	default:
		return false
	}
}

func validTaskStatus(status string) bool {
	switch status {
	case model.TaskStatusPending, model.TaskStatusProcessing,
		model.TaskStatusSucceeded, model.TaskStatusFailed:
		return true
	default:
		return false
	}
}

func toDocumentView(record *repository.DocumentRecord) dto.DocumentView {
	return dto.DocumentView{
		ID:                   record.ID,
		DocID:                record.DocID,
		Title:                record.Title,
		SourceName:           record.SourceName,
		Tags:                 record.Tags,
		Status:               record.Status,
		CurrentVersion:       record.CurrentVersion,
		CurrentVersionStatus: record.CurrentVersionStatus,
		PublishedVersion:     record.PublishedVersion,
		CreatedAt:            record.CreatedAt,
		UpdatedAt:            record.UpdatedAt,
	}
}

func toDocumentModelView(document *model.Document, currentStatus string) dto.DocumentView {
	return dto.DocumentView{
		ID:                   document.ID,
		DocID:                document.DocID,
		Title:                document.Title,
		SourceName:           document.SourceName,
		Tags:                 document.Tags,
		Status:               document.Status,
		CurrentVersion:       document.CurrentVersion,
		CurrentVersionStatus: currentStatus,
		PublishedVersion:     document.PublishedVersion,
		CreatedAt:            document.CreatedAt,
		UpdatedAt:            document.UpdatedAt,
	}
}

func toVersionView(version *model.Version) dto.VersionView {
	return dto.VersionView{
		ID:          version.ID,
		Version:     version.Version,
		FileID:      version.FileID,
		Status:      version.Status,
		ChunkCount:  version.ChunkCount,
		PublishedAt: version.PublishedAt,
		CreatedAt:   version.CreatedAt,
		UpdatedAt:   version.UpdatedAt,
	}
}

func toTaskView(task *model.Task) dto.TaskView {
	return dto.TaskView{
		ID:            task.ID,
		DocumentID:    task.DocumentID,
		DocVersion:    task.DocVersion,
		Status:        task.Status,
		Attempts:      task.Attempts,
		MaxAttempts:   task.MaxAttempts,
		NextAttemptAt: task.NextAttemptAt,
		LastError:     task.LastError,
		CreatedAt:     task.CreatedAt,
		UpdatedAt:     task.UpdatedAt,
		FinishedAt:    task.FinishedAt,
	}
}

func invalidField(field, message string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{{Field: field, Message: message}})
}
