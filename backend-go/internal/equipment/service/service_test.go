package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/equipment/dto"
	"lefit/backend/internal/equipment/model"
	"lefit/backend/internal/equipment/repository"
	filemodel "lefit/backend/internal/file/model"
	filerepo "lefit/backend/internal/file/repository"
	"lefit/backend/internal/platform/cache"
	redisclient "lefit/backend/internal/platform/redis"
)

type fakeRepo struct {
	repository.Repository
	categories        []repository.CategoryCount
	category          *model.Category
	categoryErr       error
	createCategoryErr error
	deleteCategoryErr error

	findEquipmentErr   error
	created            *model.Equipment
	status             string
	clearImage         bool
	listEquipmentCalls int
	findEquipmentCalls int
}

func (f *fakeRepo) Revision(context.Context) (string, error)                  { return "fake", nil }
func (f *fakeRepo) SharedImage(context.Context, uint64, uint64) (bool, error) { return false, nil }
func (f *fakeRepo) ListCategories(context.Context, bool) ([]repository.CategoryCount, error) {
	return f.categories, nil
}

func (f *fakeRepo) FindCategory(context.Context, uint64) (*model.Category, error) {
	if f.categoryErr != nil {
		return nil, f.categoryErr
	}
	if f.category == nil {
		return nil, repository.ErrCategoryNotFound
	}
	return f.category, nil
}

func (f *fakeRepo) CreateCategory(context.Context, *model.Category) error {
	return f.createCategoryErr
}

func (f *fakeRepo) UpdateCategory(context.Context, *model.Category) error { return nil }

func (f *fakeRepo) DeleteCategory(context.Context, uint64) error { return f.deleteCategoryErr }

func (f *fakeRepo) ListEquipment(context.Context, *string, model.Filter, int, int) ([]repository.EquipmentRecord, int64, error) {
	f.listEquipmentCalls++
	if f.created == nil {
		return nil, 0, nil
	}
	return []repository.EquipmentRecord{*recordFrom(f.created, f.status)}, 1, nil
}

func (f *fakeRepo) FindEquipment(context.Context, uint64, bool) (*repository.EquipmentRecord, error) {
	f.findEquipmentCalls++
	if f.findEquipmentErr != nil {
		return nil, f.findEquipmentErr
	}
	if f.created == nil {
		return nil, repository.ErrEquipmentNotFound
	}
	return recordFrom(f.created, f.status), nil
}

func (f *fakeRepo) CreateEquipment(_ context.Context, equipment *model.Equipment) error {
	equipment.ID = 1
	f.created = equipment
	return nil
}

func (f *fakeRepo) UpdateEquipment(_ context.Context, equipment *model.Equipment) error {
	f.created = equipment
	return nil
}

func (f *fakeRepo) UpdateEquipmentStatus(_ context.Context, _ uint64, status string, clearImage bool) error {
	f.status = status
	f.clearImage = clearImage
	if clearImage && f.created != nil {
		f.created.ImageFileID = nil
	}
	return nil
}

func (f *fakeRepo) DeleteEquipment(_ context.Context, _ uint64) error {
	f.created = nil
	return nil
}

func (f *fakeRepo) IsFileInPublishedEquipment(context.Context, uint64) (bool, error) {
	return false, nil
}

type fakeFiles struct {
	file *filemodel.File
	err  error
}

func (f *fakeFiles) FindByID(context.Context, uint64) (*filemodel.File, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.file, nil
}

func recordFrom(equipment *model.Equipment, status string) *repository.EquipmentRecord {
	if status == "" {
		status = equipment.Status
	}
	return &repository.EquipmentRecord{
		ID:             equipment.ID,
		CategoryID:     equipment.CategoryID,
		CategoryName:   "strength",
		Name:           equipment.Name,
		Summary:        equipment.Summary,
		ImageFileID:    equipment.ImageFileID,
		UsageSteps:     equipment.UsageSteps,
		TargetMuscles:  equipment.TargetMuscles,
		CommonMistakes: equipment.CommonMistakes,
		Precautions:    equipment.Precautions,
		Status:         status,
	}
}

func TestGetPublishedMapsMissingToEquipmentNotFound(t *testing.T) {
	svc := New(&fakeRepo{findEquipmentErr: repository.ErrEquipmentNotFound}, &fakeFiles{}, nil, nil)

	_, err := svc.GetPublished(context.Background(), 1)

	requireAppErr(t, err, apperr.ErrEquipmentNotFound)
}

func TestCreateEquipmentRejectsMissingCategory(t *testing.T) {
	svc := New(&fakeRepo{}, &fakeFiles{}, nil, nil)

	_, err := svc.CreateEquipment(context.Background(), 9, dto.EquipmentRequest{
		CategoryID: 99,
		Name:       "Bench",
		Summary:    "desc",
	})

	requireAppErr(t, err, apperr.ErrEquipmentCategoryNotFound)
}

func TestCreateEquipmentRejectsForeignFile(t *testing.T) {
	fileID := uint64(5)
	svc := New(
		&fakeRepo{category: &model.Category{ID: 1}},
		&fakeFiles{file: &filemodel.File{ID: fileID, OwnerUserID: 8}},
		nil,
		nil,
	)

	_, err := svc.CreateEquipment(context.Background(), 9, dto.EquipmentRequest{
		CategoryID:  1,
		Name:        "Bench",
		Summary:     "desc",
		ImageFileID: &fileID,
	})

	requireAppErr(t, err, apperr.ErrFileNotFound)
}

func TestCreateEquipmentDefaultsToDraftAndKeepsArrays(t *testing.T) {
	fileID := uint64(5)
	repo := &fakeRepo{category: &model.Category{ID: 1}}
	svc := New(repo, &fakeFiles{file: &filemodel.File{
		ID:          fileID,
		OwnerUserID: 9,
		Kind:        filemodel.KindImage,
		Purpose:     filemodel.PurposeEquipmentImage,
		Status:      filemodel.StatusReady,
	}}, nil, nil)

	result, err := svc.CreateEquipment(context.Background(), 9, dto.EquipmentRequest{
		CategoryID:     1,
		Name:           "Bench",
		Summary:        "desc",
		ImageFileID:    &fileID,
		UsageSteps:     []string{"lie down", "press"},
		TargetMuscles:  []string{"chest"},
		CommonMistakes: []string{"bounce"},
		Precautions:    []string{"spotter"},
	})

	require.NoError(t, err)
	require.Equal(t, model.StatusDraft, result.Status)
	require.Equal(t, []string{"lie down", "press"}, result.UsageSteps)
	require.Equal(t, []string{"chest"}, result.TargetMuscles)
}

func TestUpdateStatusReturnsNewStatus(t *testing.T) {
	repo := &fakeRepo{created: &model.Equipment{ID: 1, Status: model.StatusDraft}}
	svc := New(repo, &fakeFiles{}, nil, nil)

	result, err := svc.UpdateStatus(context.Background(), 1, model.StatusPublished)

	require.NoError(t, err)
	require.Equal(t, model.StatusPublished, result.Status)
}

type fakeDeleter struct {
	ids []uint64
	err error
}

func (f *fakeDeleter) DeleteSystem(_ context.Context, fileID uint64) error {
	f.ids = append(f.ids, fileID)
	return f.err
}

func TestUnpublishDeletesImageAndClearsReference(t *testing.T) {
	fileID := uint64(5)
	repo := &fakeRepo{
		created: &model.Equipment{
			ID:          1,
			Status:      model.StatusPublished,
			ImageFileID: &fileID,
		},
		status: model.StatusPublished,
	}
	deleter := &fakeDeleter{}
	svc := New(repo, &fakeFiles{}, deleter, nil)

	result, err := svc.UpdateStatus(context.Background(), 1, model.StatusDraft)

	require.NoError(t, err)
	require.Equal(t, model.StatusDraft, result.Status)
	require.Nil(t, result.ImageFileID)
	require.True(t, repo.clearImage)
	require.Equal(t, []uint64{fileID}, deleter.ids)
}

func TestUnpublishKeepsEquipmentWhenImageDeleteFails(t *testing.T) {
	fileID := uint64(5)
	repo := &fakeRepo{
		created: &model.Equipment{
			ID:          1,
			Status:      model.StatusPublished,
			ImageFileID: &fileID,
		},
		status: model.StatusPublished,
	}
	deleter := &fakeDeleter{err: apperr.ErrFileStorageUnavailable}
	svc := New(repo, &fakeFiles{}, deleter, nil)

	_, err := svc.UpdateStatus(context.Background(), 1, model.StatusDraft)

	requireAppErr(t, err, apperr.ErrFileStorageUnavailable)
	require.Equal(t, model.StatusPublished, repo.status)
	require.False(t, repo.clearImage)
}

func TestDeleteEquipmentDeletesImageAndRecord(t *testing.T) {
	fileID := uint64(5)
	repo := &fakeRepo{
		created: &model.Equipment{
			ID:          1,
			Status:      model.StatusPublished,
			ImageFileID: &fileID,
		},
		status: model.StatusPublished,
	}
	deleter := &fakeDeleter{}
	svc := New(repo, &fakeFiles{}, deleter, nil)

	err := svc.DeleteEquipment(context.Background(), 1)

	require.NoError(t, err)
	require.Equal(t, []uint64{fileID}, deleter.ids)
	require.Nil(t, repo.created)
}

func TestDeleteCategoryMapsInUse(t *testing.T) {
	svc := New(&fakeRepo{deleteCategoryErr: repository.ErrCategoryInUse}, &fakeFiles{}, nil, nil)

	err := svc.DeleteCategory(context.Background(), 1)

	requireAppErr(t, err, apperr.ErrEquipmentCategoryInUse)
}

func TestCreateCategoryMapsDuplicate(t *testing.T) {
	svc := New(&fakeRepo{createCategoryErr: repository.ErrCategoryNameTaken}, &fakeFiles{}, nil, nil)

	_, err := svc.CreateCategory(context.Background(), dto.CategoryRequest{Name: "strength"})

	requireAppErr(t, err, apperr.ErrEquipmentCategoryNameTaken)
}

func TestListPublishedKeepsEmptySlice(t *testing.T) {
	svc := New(&fakeRepo{}, &fakeFiles{}, nil, nil)

	result, err := svc.ListPublished(context.Background(), nil, 1, 10)

	require.NoError(t, err)
	require.NotNil(t, result.Items)
	require.Len(t, result.Items, 0)
}

func TestCreateEquipmentMapsMissingFile(t *testing.T) {
	fileID := uint64(5)
	svc := New(
		&fakeRepo{category: &model.Category{ID: 1}},
		&fakeFiles{err: filerepo.ErrNotFound},
		nil,
		nil,
	)

	_, err := svc.CreateEquipment(context.Background(), 9, dto.EquipmentRequest{
		CategoryID:  1,
		Name:        "Bench",
		Summary:     "desc",
		ImageFileID: &fileID,
	})

	requireAppErr(t, err, apperr.ErrFileNotFound)
}

func TestPublishedReadsUseCacheAndStatusChangeInvalidates(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("LEFIT_REDIS_URL is not set")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	cacheClient := cache.New(client)
	t.Cleanup(func() {
		_ = cacheClient.Delete(context.Background(), equipmentEpochKey)
	})
	if err := client.Set(
		context.Background(),
		equipmentEpochKey,
		time.Now().UnixNano(),
		0,
	).Err(); err != nil {
		t.Fatalf("set equipment cache epoch: %v", err)
	}

	repo := &fakeRepo{created: &model.Equipment{
		ID:         1,
		Name:       "深蹲架",
		Status:     model.StatusPublished,
		CategoryID: 1,
	}}
	svc := New(repo, &fakeFiles{}, nil, nil).
		WithCache(cacheClient, time.Minute, time.Minute, time.Minute)
	bumper := &fakeBumper{}
	svc.WithKnowledgeVersionBumper(bumper)

	first, err := svc.ListPublished(context.Background(), nil, 1, 10)
	require.NoError(t, err)
	second, err := svc.ListPublished(context.Background(), nil, 1, 10)
	require.NoError(t, err)
	require.Equal(t, 1, repo.listEquipmentCalls)
	require.Equal(t, first, second)

	detail, err := svc.GetPublished(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, "深蹲架", detail.Name)
	cachedDetail, err := svc.GetPublished(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, detail, cachedDetail)
	require.Equal(t, 1, repo.findEquipmentCalls)

	beforeStatus := repo.findEquipmentCalls
	_, err = svc.UpdateStatus(context.Background(), 1, model.StatusDraft)
	require.NoError(t, err)
	require.Equal(t, beforeStatus+2, repo.findEquipmentCalls)
	require.Equal(t, 1, bumper.calls)

	_, err = svc.ListPublished(context.Background(), nil, 1, 10)
	require.NoError(t, err)
	require.Equal(t, 2, repo.listEquipmentCalls)

	_, err = svc.GetPublished(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, beforeStatus+3, repo.findEquipmentCalls)
}

type fakeBumper struct {
	calls int
}

func (f *fakeBumper) BumpVersion(context.Context) error {
	f.calls++
	return nil
}

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, target.Code, appErr.Code)
	require.Equal(t, target.Key, appErr.Key)
}
