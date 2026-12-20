package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/knowledge/dto"
	"lefit/backend/internal/knowledge/model"
	"lefit/backend/internal/knowledge/repository"
)

type fakeRepo struct {
	document   *model.Document
	version    *model.Version
	task       *model.Task
	publishErr error
	retryErr   error
	deleteErr  error
	listRows   []repository.DocumentRecord
	listTotal  int64

	claimTask       *model.Task
	claimErr        error
	succeededTaskID uint64
	failedTaskID    uint64
	failedRetryAt   *time.Time
	failedMessage   string
	previousVersion *uint32
	versions        []model.Version
	references      map[uint64]bool
}

func (f *fakeRepo) CreateDocument(_ context.Context, document *model.Document, version *model.Version, task *model.Task) error {
	document.ID = 1
	version.ID = 1
	version.DocumentID = document.ID
	version.DocID = document.DocID
	task.ID = 1
	task.DocumentID = document.ID
	task.DocID = document.DocID
	task.DocVersion = version.Version
	f.document = document
	f.version = version
	f.task = task
	return nil
}

func (f *fakeRepo) CreateVersion(_ context.Context, documentID uint64, version *model.Version, task *model.Task) error {
	if f.document == nil {
		return repository.ErrDocumentNotFound
	}
	version.ID = 2
	version.DocumentID = documentID
	version.DocID = f.document.DocID
	version.Version = f.document.CurrentVersion + 1
	f.version = version
	task.ID = 2
	task.DocumentID = documentID
	task.DocID = f.document.DocID
	task.DocVersion = version.Version
	f.task = task
	return nil
}

func (f *fakeRepo) ListDocuments(context.Context, *string, string, int, int) ([]repository.DocumentRecord, int64, error) {
	return f.listRows, f.listTotal, nil
}

func (f *fakeRepo) FindDocument(context.Context, uint64) (*model.Document, error) {
	if f.document == nil {
		return nil, repository.ErrDocumentNotFound
	}
	return f.document, nil
}

func (f *fakeRepo) FindVersion(context.Context, string, uint32) (*model.Version, error) {
	if f.version == nil {
		return nil, repository.ErrVersionNotFound
	}
	return f.version, nil
}

func (f *fakeRepo) ListVersions(context.Context, uint64) ([]model.Version, error) {
	if f.versions != nil {
		return f.versions, nil
	}
	if f.version == nil {
		return nil, nil
	}
	return []model.Version{*f.version}, nil
}

func (f *fakeRepo) ListTasks(context.Context, uint64, int) ([]model.Task, error) {
	if f.task == nil {
		return nil, nil
	}
	return []model.Task{*f.task}, nil
}

func (f *fakeRepo) ListTaskPage(context.Context, *uint64, *string, int, int) ([]model.Task, int64, error) {
	if f.task == nil {
		return nil, 0, nil
	}
	return []model.Task{*f.task}, 1, nil
}

func (f *fakeRepo) ClaimTask(context.Context, string, time.Time, time.Duration) (*model.Task, error) {
	if f.claimErr != nil {
		return nil, f.claimErr
	}
	if f.claimTask == nil {
		return nil, repository.ErrNoTask
	}
	f.claimTask.Attempts++
	return f.claimTask, nil
}

func (f *fakeRepo) MarkTaskSucceeded(_ context.Context, taskID uint64, _ string, _ uint32, _ uint32, _ time.Time) error {
	f.succeededTaskID = taskID
	return nil
}

func (f *fakeRepo) MarkTaskFailed(
	_ context.Context,
	taskID uint64,
	_ string,
	_ uint32,
	message string,
	retryAt *time.Time,
	_ time.Time,
) error {
	f.failedTaskID = taskID
	f.failedMessage = message
	f.failedRetryAt = retryAt
	return nil
}

func (f *fakeRepo) RenewLease(context.Context, uint64, string, time.Time) error {
	return nil
}

func (f *fakeRepo) PublishVersion(_ context.Context, _ uint64, version uint32) (*model.Document, *uint32, error) {
	if f.publishErr != nil {
		return nil, nil, f.publishErr
	}
	f.document.PublishedVersion = &version
	f.document.Status = model.DocumentStatusPublished
	return f.document, f.previousVersion, nil
}

func (f *fakeRepo) UnpublishDocument(context.Context, uint64) (*model.Document, *uint32, error) {
	f.document.PublishedVersion = nil
	f.document.Status = model.DocumentStatusUnpublished
	return f.document, f.previousVersion, nil
}

func (f *fakeRepo) DeleteDocument(context.Context, uint64) (*model.Document, *uint32, error) {
	if f.deleteErr != nil {
		return nil, nil, f.deleteErr
	}
	f.document.Status = model.DocumentStatusDeleted
	return f.document, f.previousVersion, nil
}

func (f *fakeRepo) RetryTask(context.Context, uint64) (*model.Task, error) {
	if f.retryErr != nil {
		return nil, f.retryErr
	}
	f.task.Status = model.TaskStatusPending
	f.task.Attempts = 0
	return f.task, nil
}

func (f *fakeRepo) PublishedState(context.Context) (uint64, []repository.PublishedDoc, error) {
	return 1, nil, nil
}

func (f *fakeRepo) BumpVersion(context.Context) error {
	return nil
}

func (f *fakeRepo) IsFileReferenced(_ context.Context, fileID uint64) (bool, error) {
	if f.references != nil {
		return f.references[fileID], nil
	}
	return false, nil
}

func TestCreateDocumentBuildsPendingVersionAndTask(t *testing.T) {
	repo := &fakeRepo{}
	svc := New(repo, nil)

	detail, err := svc.CreateDocument(context.Background(), 9, dto.UploadMetadata{
		Title:      " 深蹲指南 ",
		SourceName: "squat.pdf",
		Tags:       "腿部,力量",
	}, 5)

	require.NoError(t, err)
	require.Equal(t, "深蹲指南", detail.Title)
	require.Equal(t, model.DocumentStatusDraft, detail.Status)
	require.Equal(t, uint32(1), detail.CurrentVersion)
	require.Equal(t, model.VersionStatusPending, detail.CurrentVersionStatus)
	require.Equal(t, model.VersionStatusPending, repo.version.Status)
	require.Equal(t, model.TaskStatusPending, repo.task.Status)
	require.Equal(t, uint8(3), repo.task.MaxAttempts)
	require.Equal(t, uint64(5), repo.version.FileID)
}

func TestCreateDocumentRejectsBlankTitle(t *testing.T) {
	svc := New(&fakeRepo{}, nil)

	_, err := svc.CreateDocument(context.Background(), 9, dto.UploadMetadata{
		Title:      " ",
		SourceName: "squat.pdf",
	}, 5)

	requireAppErr(t, err, apperr.ErrInvalidInput)
}

func TestPublishVersionMapsNotReady(t *testing.T) {
	repo := &fakeRepo{publishErr: repository.ErrVersionNotReady}
	svc := New(repo, nil)

	_, err := svc.PublishVersion(context.Background(), 1, 1)

	requireAppErr(t, err, apperr.ErrKnowledgeVersionNotReady)
}

func TestRetryTaskMapsNotFailed(t *testing.T) {
	repo := &fakeRepo{retryErr: repository.ErrTaskNotFailed}
	svc := New(repo, nil)

	_, err := svc.RetryTask(context.Background(), 1)

	requireAppErr(t, err, apperr.ErrKnowledgeTaskNotFailed)
}

func TestDeleteDocumentMapsNotFound(t *testing.T) {
	repo := &fakeRepo{deleteErr: repository.ErrDocumentNotFound}
	svc := New(repo, nil)

	err := svc.DeleteDocument(context.Background(), 1)

	requireAppErr(t, err, apperr.ErrKnowledgeDocumentNotFound)
}

func TestListDocumentsMapsRows(t *testing.T) {
	published := uint32(2)
	repo := &fakeRepo{
		listRows: []repository.DocumentRecord{{
			ID:                   1,
			DocID:                "doc-1",
			Title:                "深蹲指南",
			SourceName:           "squat.pdf",
			Status:               model.DocumentStatusPublished,
			CurrentVersion:       2,
			CurrentVersionStatus: model.VersionStatusIndexed,
			PublishedVersion:     &published,
		}},
		listTotal: 1,
	}
	svc := New(repo, nil)

	result, err := svc.ListDocuments(context.Background(), nil, "", 1, 10)

	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "doc-1", result.Items[0].DocID)
	require.Equal(t, model.VersionStatusIndexed, result.Items[0].CurrentVersionStatus)
}

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, target.Code, appErr.Code)
	require.Equal(t, target.Key, appErr.Key)
}

type cleanupCall struct {
	docID   string
	version *uint32
}

type fakeCleaner struct {
	calls chan cleanupCall
}

func (f *fakeCleaner) DeleteKnowledgeVectors(
	_ context.Context,
	docID string,
	version *uint32,
	_ string,
) error {
	if f.calls != nil {
		f.calls <- cleanupCall{docID: docID, version: version}
	}
	return nil
}

func waitCleanup(t *testing.T, calls chan cleanupCall) cleanupCall {
	t.Helper()
	select {
	case call := <-calls:
		return call
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup was not called")
		return cleanupCall{}
	}
}

func TestPublishVersionCleansPreviousVersion(t *testing.T) {
	previous := uint32(1)
	repo := &fakeRepo{
		document:        &model.Document{ID: 1, DocID: "doc-1", CurrentVersion: 2},
		version:         &model.Version{Version: 2, Status: model.VersionStatusIndexed},
		previousVersion: &previous,
	}
	cleaner := &fakeCleaner{calls: make(chan cleanupCall, 1)}
	svc := NewWithCleaner(repo, cleaner, nil)

	_, err := svc.PublishVersion(context.Background(), 1, 2)

	require.NoError(t, err)
	call := waitCleanup(t, cleaner.calls)
	require.Equal(t, "doc-1", call.docID)
	require.NotNil(t, call.version)
	require.Equal(t, uint32(1), *call.version)
}

func TestUnpublishCleansAllDocumentVectors(t *testing.T) {
	published := uint32(1)
	repo := &fakeRepo{
		document:        &model.Document{ID: 1, DocID: "doc-1", PublishedVersion: &published},
		version:         &model.Version{Version: 1},
		previousVersion: &published,
	}
	cleaner := &fakeCleaner{calls: make(chan cleanupCall, 1)}
	svc := NewWithCleaner(repo, cleaner, nil)

	_, err := svc.UnpublishDocument(context.Background(), 1)

	require.NoError(t, err)
	call := waitCleanup(t, cleaner.calls)
	require.Equal(t, "doc-1", call.docID)
	require.Nil(t, call.version)
}

func TestDeleteCleansAllDocumentVectors(t *testing.T) {
	repo := &fakeRepo{
		document: &model.Document{ID: 1, DocID: "doc-1"},
		version:  &model.Version{Version: 1},
	}
	cleaner := &fakeCleaner{calls: make(chan cleanupCall, 1)}
	svc := NewWithCleaner(repo, cleaner, nil)

	err := svc.DeleteDocument(context.Background(), 1)

	require.NoError(t, err)
	call := waitCleanup(t, cleaner.calls)
	require.Equal(t, "doc-1", call.docID)
	require.Nil(t, call.version)
}

type fakeFileDeleter struct {
	ids []uint64
	err error
}

func (f *fakeFileDeleter) DeleteSystem(_ context.Context, fileID uint64) error {
	if f.err != nil {
		return f.err
	}
	f.ids = append(f.ids, fileID)
	return nil
}

func TestDeleteDocumentDeletesUnreferencedVersionFiles(t *testing.T) {
	repo := &fakeRepo{
		document: &model.Document{ID: 1, DocID: "doc-1"},
		versions: []model.Version{{FileID: 5}, {FileID: 7}, {FileID: 5}},
		references: map[uint64]bool{
			7: true,
		},
	}
	deleter := &fakeFileDeleter{}
	svc := NewWithServices(repo, nil, deleter, nil)

	err := svc.DeleteDocument(context.Background(), 1)

	require.NoError(t, err)
	require.Equal(t, []uint64{5}, deleter.ids)
}
