package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/file/dto"
	"lefit/backend/internal/file/model"
	"lefit/backend/internal/file/repository"
	"lefit/backend/internal/platform/ossstore"
)

type fakeRepo struct {
	files        map[uint64]*model.File
	next         uint64
	err          error
	readyCalls   int
	failed       map[uint64]string
	stickerCount int64
}

func (f *fakeRepo) Create(_ context.Context, file *model.File) error {
	if f.err != nil {
		return f.err
	}
	if f.files == nil {
		f.files = make(map[uint64]*model.File)
	}
	f.next++
	file.ID = f.next
	f.files[file.ID] = file
	return nil
}

func (f *fakeRepo) FindByID(_ context.Context, id uint64) (*model.File, error) {
	if f.err != nil {
		return nil, f.err
	}
	file, ok := f.files[id]
	if !ok || file.DeletedAt != nil {
		return nil, repository.ErrNotFound
	}
	return file, nil
}

func (f *fakeRepo) MarkReady(
	_ context.Context, id uint64, objectKey string,
	sizeBytes int64,
	width, height int,
	confirmedAt time.Time,
) error {
	file, ok := f.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	file.ObjectKey = objectKey
	file.Status = model.StatusReady
	file.ErrorKey = ""
	file.SizeBytes = sizeBytes
	file.Width = width
	file.Height = height
	file.ConfirmedAt = &confirmedAt
	f.readyCalls++
	return nil
}

func (f *fakeRepo) MarkFailed(_ context.Context, id uint64, errorKey string) error {
	file, ok := f.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	file.Status = model.StatusFailed
	file.ErrorKey = errorKey
	if f.failed == nil {
		f.failed = make(map[uint64]string)
	}
	f.failed[id] = errorKey
	return nil
}

func (f *fakeRepo) MarkExpired(_ context.Context, id uint64) error {
	file, ok := f.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	file.Status = model.StatusExpired
	return nil
}

func (f *fakeRepo) ListPendingBefore(
	_ context.Context,
	before time.Time,
	limit int,
) ([]model.File, error) {
	files := make([]model.File, 0)
	for _, file := range f.files {
		if file.Status != model.StatusPending || file.DeletedAt != nil {
			continue
		}
		if file.CreatedAt.After(before) {
			continue
		}
		files = append(files, *file)
	}
	if len(files) > limit {
		files = files[:limit]
	}
	return files, nil
}

func (f *fakeRepo) SoftDelete(_ context.Context, id uint64, deletedAt time.Time) error {
	file, ok := f.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	file.DeletedAt = &deletedAt
	return nil
}

func (f *fakeRepo) CreateSticker(_ context.Context, file *model.File) (*model.File, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.files == nil {
		f.files = make(map[uint64]*model.File)
	}
	for _, existing := range f.files {
		if existing.ParentFileID != nil && file.ParentFileID != nil &&
			*existing.ParentFileID == *file.ParentFileID &&
			existing.Variant == file.Variant &&
			stringValue(existing.StickerStyle) == stringValue(file.StickerStyle) &&
			stringValue(existing.StyleVersion) == stringValue(file.StyleVersion) &&
			existing.DeletedAt == nil {
			return existing, nil
		}
	}
	f.next++
	file.ID = f.next
	file.CreatedAt = fixedNow
	f.files[file.ID] = file
	return file, nil
}

func (f *fakeRepo) IsReferenced(_ context.Context, _ uint64) (bool, error) {
	return false, nil
}

func (f *fakeRepo) ListUnreferencedPrivateFiles(
	_ context.Context,
	_ time.Time,
	_ int,
) ([]model.File, error) {
	return nil, nil
}

func (f *fakeRepo) CountStickersCreatedSince(
	_ context.Context,
	_ uint64,
	_ time.Time,
) (int64, error) {
	return f.stickerCount, nil
}

func (f *fakeRepo) FindSticker(
	_ context.Context,
	parentID uint64,
	style, styleVersion string,
) (*model.File, error) {
	for _, file := range f.files {
		if file.ParentFileID != nil && *file.ParentFileID == parentID &&
			file.Variant == model.VariantSticker &&
			stringValue(file.StickerStyle) == style &&
			stringValue(file.StyleVersion) == styleVersion &&
			file.DeletedAt == nil {
			return file, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRepo) ClaimStickerTask(
	_ context.Context,
	workerID string,
	now time.Time,
	lease time.Duration,
	_ int,
) (*model.File, error) {
	for id := uint64(1); id <= f.next; id++ {
		file, ok := f.files[id]
		if !ok || file.Variant != model.VariantSticker || file.Status != model.StatusPending ||
			file.DeletedAt != nil {
			continue
		}
		leaseUntil := now.Add(lease)
		file.StickerClaimedBy = &workerID
		file.StickerLeaseExpires = &leaseUntil
		file.StickerAttempts++
		copy := *file
		return &copy, nil
	}
	return nil, nil
}

func (f *fakeRepo) MarkStickerReady(
	_ context.Context,
	id uint64,
	sizeBytes int64,
	width, height int,
	sha256 string,
	lowConfidence bool,
	at time.Time,
) error {
	file, ok := f.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	file.Status = model.StatusReady
	file.ErrorKey = ""
	file.SizeBytes = sizeBytes
	file.Width = width
	file.Height = height
	file.Sha256 = &sha256
	file.StickerLowConfidence = lowConfidence
	file.ConfirmedAt = &at
	file.StickerClaimedBy = nil
	file.StickerLeaseExpires = nil
	return nil
}

func (f *fakeRepo) MarkStickerFailed(_ context.Context, id uint64, errorKey string) error {
	file, ok := f.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	file.Status = model.StatusFailed
	file.ErrorKey = errorKey
	file.StickerClaimedBy = nil
	file.StickerLeaseExpires = nil
	return nil
}

func (f *fakeRepo) ScheduleStickerRetry(_ context.Context, id uint64, next time.Time) error {
	file, ok := f.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	file.Status = model.StatusPending
	file.ErrorKey = ""
	file.StickerNextAttemptAt = &next
	file.StickerClaimedBy = nil
	file.StickerLeaseExpires = nil
	return nil
}

func (f *fakeRepo) ResetSticker(_ context.Context, id uint64, now time.Time) error {
	file, ok := f.files[id]
	if !ok || file.Status != model.StatusFailed {
		return repository.ErrNotFound
	}
	file.Status = model.StatusPending
	file.ErrorKey = ""
	file.StickerAttempts = 0
	file.StickerNextAttemptAt = &now
	file.StickerClaimedBy = nil
	file.StickerLeaseExpires = nil
	file.ConfirmedAt = nil
	return nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

type fakeStore struct {
	bucket          string
	endpoint        string
	presignTTL      time.Duration
	assumeCreds     *ossstore.TemporaryCredentials
	assumeErr       error
	assumedKey      string
	assumedTTL      time.Duration
	head            *ossstore.ObjectMeta
	headErr         error
	image           *ossstore.ImageInfo
	imageErr        error
	objectData      []byte
	readErr         error
	deleteErr       error
	deletedKeys     []string
	putErr          error
	puts            map[string][]byte
	putContentTypes []string
	signedURL       string
	signErr         error
	headCalls       int
}

func (f *fakeStore) Bucket() string { return f.bucket }

func (f *fakeStore) PublicEndpoint() string { return f.endpoint }

func (f *fakeStore) PresignTTL() time.Duration { return f.presignTTL }

func (f *fakeStore) AssumePutObject(
	_ context.Context,
	objectKey, _ string,
	ttl time.Duration,
) (*ossstore.TemporaryCredentials, error) {
	f.assumedKey = objectKey
	f.assumedTTL = ttl
	if f.assumeErr != nil {
		return nil, f.assumeErr
	}
	return f.assumeCreds, nil
}

func (f *fakeStore) HeadObject(context.Context, string) (*ossstore.ObjectMeta, error) {
	f.headCalls++
	if f.headErr != nil {
		return nil, f.headErr
	}
	return f.head, nil
}

func (f *fakeStore) ReadObject(context.Context, string) (io.ReadCloser, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	return io.NopCloser(bytes.NewReader(f.objectData)), nil
}

func (f *fakeStore) DeleteObject(_ context.Context, objectKey string) error {
	f.deletedKeys = append(f.deletedKeys, objectKey)
	return f.deleteErr
}

func (f *fakeStore) PutObject(
	_ context.Context,
	objectKey string,
	reader io.Reader,
	size int64,
	contentType string,
) error {
	if f.putErr != nil {
		return f.putErr
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return errors.New("size mismatch")
	}
	if f.puts == nil {
		f.puts = make(map[string][]byte)
	}
	f.puts[objectKey] = data
	f.putContentTypes = append(f.putContentTypes, contentType)
	return nil
}

func (f *fakeStore) SignGetURL(context.Context, string, time.Duration) (string, error) {
	if f.signErr != nil {
		return "", f.signErr
	}
	return f.signedURL, nil
}

func (f *fakeStore) ImageInfo(context.Context, string) (*ossstore.ImageInfo, error) {
	if f.imageErr != nil {
		return nil, f.imageErr
	}
	return f.image, nil
}

type fakeChecker struct {
	allowed bool
	err     error
}

func (f *fakeChecker) IsFileInPublishedEquipment(context.Context, uint64) (bool, error) {
	return f.allowed, f.err
}

type fakeValidator struct {
	err      error
	called   bool
	filename string
	mimeType string
	data     []byte
}

func (f *fakeValidator) ValidateDocument(
	_ context.Context,
	filename, mimeType string,
	data []byte,
) error {
	f.called = true
	f.filename = filename
	f.mimeType = mimeType
	f.data = data
	return f.err
}

var fixedNow = time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC)

func newTestService(repo *fakeRepo) (*Service, *fakeStore, *fakeValidator, *fakeChecker) {
	store := &fakeStore{
		bucket:     "lefit-test",
		endpoint:   "https://oss-cn-hangzhou.aliyuncs.com",
		presignTTL: 15 * time.Minute,
		assumeCreds: &ossstore.TemporaryCredentials{
			AccessKeyID:     "sts-ak",
			AccessKeySecret: "sts-sk",
			SecurityToken:   "sts-token",
			Expiration:      fixedNow.Add(15 * time.Minute),
		},
	}
	validator := &fakeValidator{}
	checker := &fakeChecker{}
	svc := New(repo, store, checker, validator, Options{
		Env:            "dev",
		MaxImageBytes:  1 << 20,
		MaxDocBytes:    2 << 20,
		MaxImagePixels: 1_000_000,
		PresignTTL:     15 * time.Minute,
	}, nil)
	svc.now = func() time.Time { return fixedNow }
	return svc, store, validator, checker
}

func presignImage(t *testing.T, svc *Service, repo *fakeRepo, store *fakeStore, size int64) *dto.PresignView {
	t.Helper()
	result, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeEquipmentImage,
		Filename:    "../photo.PNG",
		SizeBytes:   size,
		ContentType: "image/png; charset=binary",
	})
	require.NoError(t, err)
	require.Equal(t, store.assumedKey, result.ObjectKey)
	require.Equal(t, model.StatusPending, repo.files[result.FileID].Status)
	return result
}

func TestPresignCreatesPendingFileWithScopedCredentials(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)

	result, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeEquipmentImage,
		Filename:    "../photo.PNG",
		SizeBytes:   1024,
		ContentType: "image/png",
	})

	require.NoError(t, err)
	require.Regexp(t, regexp.MustCompile(`^dev/7/2026/12/[0-9a-f-]{36}\.png$`), result.ObjectKey)
	require.Equal(t, "lefit-test", result.Bucket)
	require.Equal(t, "https://oss-cn-hangzhou.aliyuncs.com", result.Endpoint)
	require.Equal(t, "sts-ak", result.AccessKeyID)
	require.Equal(t, "sts-sk", result.AccessKeySecret)
	require.Equal(t, "sts-token", result.SecurityToken)
	require.Equal(t, fixedNow.Add(15*time.Minute), result.Expiration)
	require.Equal(t, result.ObjectKey, store.assumedKey)
	require.Equal(t, 15*time.Minute, store.assumedTTL)

	file := repo.files[result.FileID]
	require.Equal(t, model.KindImage, file.Kind)
	require.Equal(t, "image/png", file.MimeType)
	require.Equal(t, int64(1024), file.SizeBytes)
	require.Equal(t, "photo.PNG", file.OriginalName)
	require.Equal(t, model.StatusPending, file.Status)
}

func TestPresignValidation(t *testing.T) {
	repo := &fakeRepo{}
	svc, _, _, _ := newTestService(repo)

	_, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeEquipmentImage,
		Filename:    "photo.png",
		SizeBytes:   10,
		ContentType: "image/jpeg",
	})
	requireAppErr(t, err, apperr.ErrFileUploadInvalid)

	_, err = svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeEquipmentImage,
		Filename:    "photo.png",
		SizeBytes:   (1 << 20) + 1,
		ContentType: "image/png",
	})
	requireAppErr(t, err, apperr.ErrFileTooLarge)

	_, err = svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeKnowledgeDocument,
		Filename:    "guide.pdf",
		SizeBytes:   (2 << 20) + 1,
		ContentType: "application/pdf",
	})
	requireAppErr(t, err, apperr.ErrKnowledgeFileTooLarge)

	_, err = svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     "unknown",
		Filename:    "photo.png",
		SizeBytes:   10,
		ContentType: "image/png",
	})
	requireAppErr(t, err, apperr.ErrFileUploadInvalid)
}

func TestPresignMapsSTSfailureToStorageUnavailable(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	store.assumeErr = errors.New("sts down")

	_, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeFoodImage,
		Filename:    "meal.jpg",
		SizeBytes:   10,
		ContentType: "image/jpeg",
	})

	requireAppErr(t, err, apperr.ErrFileStorageUnavailable)
	require.Empty(t, repo.files)
}

func TestConfirmMarksImageReady(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)
	store.head = &ossstore.ObjectMeta{SizeBytes: 512, ContentType: "image/png"}
	store.image = &ossstore.ImageInfo{Width: 800, Height: 600, Format: "png"}

	result, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{})

	require.NoError(t, err)
	require.Equal(t, model.StatusReady, result.Status)
	require.Equal(t, 800, result.Width)
	require.Equal(t, 600, result.Height)
	require.Equal(t, 1, repo.readyCalls)
	require.Nil(t, result.Sticker)
}

func TestConfirmFoodImageCreatesPendingSticker(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeFoodImage,
		Filename:    "meal.jpg",
		SizeBytes:   512,
		ContentType: "image/jpeg",
	})
	require.NoError(t, err)
	store.head = &ossstore.ObjectMeta{SizeBytes: 512, ContentType: "image/jpeg"}
	store.image = &ossstore.ImageInfo{Width: 800, Height: 600, Format: "jpg"}

	result, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{
		StickerStyle: model.StickerStyleCutout,
	})

	require.NoError(t, err)
	require.NotNil(t, result.Sticker)
	require.Equal(t, model.StatusPending, result.Sticker.Status)
	require.Equal(t, model.StickerStyleCutout, result.Sticker.StickerStyle)
	require.Equal(t, DefaultStickerStyleVersionCutout, result.Sticker.StyleVersion)
	sticker := repo.files[result.Sticker.FileID]
	require.Equal(t, model.PurposeFoodSticker, sticker.Purpose)
	require.Equal(t, model.VariantSticker, sticker.Variant)
	require.Equal(t, uploaded.FileID, *sticker.ParentFileID)
	require.Equal(t, model.StatusPending, sticker.Status)
	require.Regexp(t, regexp.MustCompile(`^dev/7/2026/12/[0-9a-f-]{36}\.png$`), sticker.ObjectKey)
}

func TestConfirmFoodImageStickerIsIdempotent(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeFoodImage,
		Filename:    "meal.jpg",
		SizeBytes:   512,
		ContentType: "image/jpeg",
	})
	require.NoError(t, err)
	store.head = &ossstore.ObjectMeta{SizeBytes: 512, ContentType: "image/jpeg"}
	store.image = &ossstore.ImageInfo{Width: 800, Height: 600, Format: "jpg"}

	first, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{})
	require.NoError(t, err)
	second, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{})
	require.NoError(t, err)

	require.Equal(t, first.Sticker.FileID, second.Sticker.FileID)
	stickerCount := 0
	for _, file := range repo.files {
		if file.Variant == model.VariantSticker {
			stickerCount++
		}
	}
	require.Equal(t, 1, stickerCount)
}

func TestConfirmChatImageDoesNotCreateSticker(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeChatImage,
		Filename:    "chat.jpg",
		SizeBytes:   512,
		ContentType: "image/jpeg",
	})
	require.NoError(t, err)
	store.head = &ossstore.ObjectMeta{SizeBytes: 512, ContentType: "image/jpeg"}
	store.image = &ossstore.ImageInfo{Width: 800, Height: 600, Format: "jpg"}

	result, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{})
	require.NoError(t, err)
	require.Nil(t, result.Sticker)
}

func TestConfirmStickerStyleRejectedForNonFoodImage(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)
	store.head = &ossstore.ObjectMeta{SizeBytes: 512, ContentType: "image/png"}
	store.image = &ossstore.ImageInfo{Width: 800, Height: 600, Format: "png"}

	_, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{
		StickerStyle: model.StickerStylePixel,
	})
	requireAppErr(t, err, apperr.ErrFileUploadInvalid)
}

func TestAdminCannotSignPrivateImage(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {
			ID:          1,
			OwnerUserID: 7,
			ObjectKey:   "dev/7/2026/12/private.jpg",
			MimeType:    "image/jpeg",
			Kind:        model.KindImage,
			Purpose:     model.PurposeFoodImage,
			Variant:     model.VariantOriginal,
			Status:      model.StatusReady,
		},
	}}
	svc, _, _, _ := newTestService(repo)

	_, err := svc.SignURL(context.Background(), 99, 1, true, time.Minute)
	requireAppErr(t, err, apperr.ErrFileNotFound)
}

func TestConfirmRejectsMetadataMismatchAndCleansObject(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)
	store.head = &ossstore.ObjectMeta{SizeBytes: 513, ContentType: "image/png"}

	_, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{})

	requireAppErr(t, err, apperr.ErrFileUploadInvalid)
	require.Equal(t, []string{uploaded.ObjectKey}, store.deletedKeys)
	require.Equal(t, apperr.ErrFileUploadInvalid.Key, repo.failed[uploaded.FileID])
}

func TestConfirmRejectsOversizePixelsAndCleansObject(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)
	store.head = &ossstore.ObjectMeta{SizeBytes: 512, ContentType: "image/png"}
	store.image = &ossstore.ImageInfo{Width: 2000, Height: 1000, Format: "png"}

	_, err := svc.Confirm(context.Background(), 7, uploaded.FileID, dto.ConfirmRequest{})

	requireAppErr(t, err, apperr.ErrFileUploadInvalid)
	require.Equal(t, []string{uploaded.ObjectKey}, store.deletedKeys)
}

func TestConfirmDocumentValidatesThroughPython(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, validator, _ := newTestService(repo)
	uploaded, err := svc.Presign(context.Background(), 9, dto.PresignRequest{
		Purpose:     PurposeKnowledgeDocument,
		Filename:    "guide.md",
		SizeBytes:   20,
		ContentType: "text/markdown",
	})
	require.NoError(t, err)
	store.head = &ossstore.ObjectMeta{SizeBytes: 20, ContentType: "text/markdown"}
	store.objectData = []byte("# 深蹲\n膝盖不要内扣")

	result, err := svc.Confirm(context.Background(), 9, uploaded.FileID, dto.ConfirmRequest{})

	require.NoError(t, err)
	require.Equal(t, model.StatusReady, result.Status)
	require.True(t, validator.called)
	require.Equal(t, "guide.md", validator.filename)
	require.Equal(t, store.objectData, validator.data)
}

func TestConfirmDocumentValidationFailureCleansObject(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, validator, _ := newTestService(repo)
	uploaded, err := svc.Presign(context.Background(), 9, dto.PresignRequest{
		Purpose:     PurposeKnowledgeDocument,
		Filename:    "guide.md",
		SizeBytes:   20,
		ContentType: "text/markdown",
	})
	require.NoError(t, err)
	store.head = &ossstore.ObjectMeta{SizeBytes: 20, ContentType: "text/markdown"}
	store.objectData = []byte("bad")
	validator.err = errors.New("parse failed")

	_, err = svc.Confirm(context.Background(), 9, uploaded.FileID, dto.ConfirmRequest{})

	requireAppErr(t, err, apperr.ErrFileUploadInvalid)
	require.Equal(t, []string{uploaded.ObjectKey}, store.deletedKeys)
	require.Equal(t, apperr.ErrFileUploadInvalid.Key, repo.failed[uploaded.FileID])
}

func TestConfirmIsIdempotentForReadyFile(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {
			ID:          1,
			OwnerUserID: 7,
			ObjectKey:   "dev/7/2026/12/x.png",
			MimeType:    "image/png",
			Kind:        model.KindImage,
			SizeBytes:   10,
			Status:      model.StatusReady,
			Width:       10,
			Height:      10,
		},
	}}
	svc, store, _, _ := newTestService(repo)

	result, err := svc.Confirm(context.Background(), 7, 1, dto.ConfirmRequest{})

	require.NoError(t, err)
	require.Equal(t, model.StatusReady, result.Status)
	require.Zero(t, store.headCalls)
}

func TestSignURLRequiresReadyAndOwnership(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, checker := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)

	_, err := svc.SignURL(context.Background(), 7, uploaded.FileID, false, time.Minute)
	requireAppErr(t, err, apperr.ErrFileNotConfirmed)

	file := repo.files[uploaded.FileID]
	file.Status = model.StatusReady
	store.signedURL = "https://example.com/signed"

	result, err := svc.SignURL(context.Background(), 7, uploaded.FileID, false, 5*time.Minute)
	require.NoError(t, err)
	require.Equal(t, store.signedURL, result.URL)
	require.Equal(t, int64(300), result.ExpiresIn)

	_, err = svc.SignURL(context.Background(), 8, uploaded.FileID, false, time.Minute)
	requireAppErr(t, err, apperr.ErrFileNotFound)

	checker.allowed = true
	_, err = svc.SignURL(context.Background(), 8, uploaded.FileID, false, time.Minute)
	require.NoError(t, err)

	_, err = svc.SignURL(context.Background(), 7, uploaded.FileID, false, 16*time.Minute)
	requireAppErr(t, err, apperr.ErrFileUploadInvalid)
}

func TestDeleteRemovesObjectAndSoftDeletesRecord(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)

	err := svc.Delete(context.Background(), 7, uploaded.FileID, false)
	require.NoError(t, err)
	require.Equal(t, []string{uploaded.ObjectKey}, store.deletedKeys)
	require.NotNil(t, repo.files[uploaded.FileID].DeletedAt)

	err = svc.Delete(context.Background(), 8, uploaded.FileID, false)
	requireAppErr(t, err, apperr.ErrFileNotFound)
}

func TestDeleteIgnoresMissingObject(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)
	store.deleteErr = ossstore.ErrObjectNotFound

	err := svc.Delete(context.Background(), 7, uploaded.FileID, false)

	require.NoError(t, err)
	require.NotNil(t, repo.files[uploaded.FileID].DeletedAt)
}

func TestOpenInternalRequiresReady(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)

	_, _, err := svc.OpenInternal(context.Background(), uploaded.FileID)
	requireAppErr(t, err, apperr.ErrFileNotConfirmed)

	repo.files[uploaded.FileID].Status = model.StatusReady
	store.objectData = []byte("abc")
	file, reader, err := svc.OpenInternal(context.Background(), uploaded.FileID)
	require.NoError(t, err)
	require.Equal(t, uploaded.FileID, file.ID)
	_ = reader.Close()
}

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, target.Code, appErr.Code)
	require.Equal(t, target.Key, appErr.Key)
}
