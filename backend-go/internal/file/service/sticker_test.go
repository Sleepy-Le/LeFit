package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/file/model"
)

type fakeRenderer struct {
	result *ai.StickerRenderResult
	err    error
	called int
	last   ai.StickerRenderRequest
}

func (f *fakeRenderer) RenderSticker(
	_ context.Context,
	payload ai.StickerRenderRequest,
) (*ai.StickerRenderResult, error) {
	f.called++
	f.last = payload
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

func testPNG(t *testing.T) ([]byte, string) {
	t.Helper()
	imageValue := image.NewRGBA(image.Rect(0, 0, 8, 6))
	imageValue.Set(1, 1, color.RGBA{R: 255, A: 255})
	var buffer bytes.Buffer
	require.NoError(t, png.Encode(&buffer, imageValue))
	data := buffer.Bytes()
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:])
}

func newStickerTask(parentID, id uint64) *model.File {
	style := model.StickerStylePixel
	version := DefaultStickerStyleVersionPixel
	parent := parentID
	return &model.File{
		ID:              id,
		OwnerUserID:     7,
		ParentFileID:    &parent,
		ObjectKey:       "dev/7/2026/12/sticker.png",
		Kind:            model.KindImage,
		Variant:         model.VariantSticker,
		Purpose:         model.PurposeFoodSticker,
		StickerStyle:    &style,
		StyleVersion:    &version,
		StickerAttempts: 1,
		Status:          model.StatusPending,
	}
}

func TestProcessStickerWritesReadyFile(t *testing.T) {
	data, digest := testPNG(t)
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {ID: 1, OwnerUserID: 7, Kind: model.KindImage, Purpose: model.PurposeFoodImage,
			Variant: model.VariantOriginal, Status: model.StatusReady},
		2: newStickerTask(1, 2),
	}}
	svc, store, _, _ := newTestService(repo)
	renderer := &fakeRenderer{result: &ai.StickerRenderResult{
		ImageBase64:   base64.StdEncoding.EncodeToString(data),
		MimeType:      "image/png",
		Width:         8,
		Height:        6,
		Sha256:        digest,
		LowConfidence: true,
	}}
	svc.WithStickerRenderer(renderer)

	svc.processSticker(context.Background(), repo.files[2])

	sticker := repo.files[2]
	require.Equal(t, model.StatusReady, sticker.Status)
	require.Equal(t, 8, sticker.Width)
	require.Equal(t, 6, sticker.Height)
	require.True(t, sticker.StickerLowConfidence)
	require.Equal(t, int64(len(data)), sticker.SizeBytes)
	require.Equal(t, data, store.puts[sticker.ObjectKey])
	require.Equal(t, []string{"image/png"}, store.putContentTypes)
	require.Equal(t, uint64(1), renderer.last.SourceFileID)
	require.Equal(t, model.StickerStylePixel, renderer.last.StickerStyle)
}

func TestProcessStickerRetriesThenFails(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {ID: 1, OwnerUserID: 7, Kind: model.KindImage, Purpose: model.PurposeFoodImage,
			Variant: model.VariantOriginal, Status: model.StatusReady},
		2: newStickerTask(1, 2),
	}}
	svc, _, _, _ := newTestService(repo)
	renderer := &fakeRenderer{err: errors.New("model down")}
	svc.WithStickerRenderer(renderer)
	svc.stickerMaxAttempts = 2

	svc.processSticker(context.Background(), repo.files[2])
	require.Equal(t, model.StatusPending, repo.files[2].Status)
	require.NotNil(t, repo.files[2].StickerNextAttemptAt)

	repo.files[2].StickerAttempts = 2
	svc.processSticker(context.Background(), repo.files[2])
	require.Equal(t, model.StatusFailed, repo.files[2].Status)
	require.Equal(t, apperr.ErrFoodStickerRenderFailed.Key, repo.files[2].ErrorKey)
}

func TestProcessStickerReleasesLeaseOnShutdown(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {ID: 1, OwnerUserID: 7, Kind: model.KindImage, Purpose: model.PurposeFoodImage,
			Variant: model.VariantOriginal, Status: model.StatusReady},
		2: newStickerTask(1, 2),
	}}
	svc, _, _, _ := newTestService(repo)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc.processSticker(ctx, repo.files[2])

	require.Equal(t, model.StatusPending, repo.files[2].Status)
	require.NotNil(t, repo.files[2].StickerNextAttemptAt)
	require.Nil(t, repo.files[2].StickerLeaseExpires)
}

func TestEnsureStickerRejectsOtherOwner(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {ID: 1, OwnerUserID: 7, Kind: model.KindImage, Purpose: model.PurposeFoodImage,
			Variant: model.VariantOriginal, Status: model.StatusReady},
	}}
	svc, _, _, _ := newTestService(repo)

	_, err := svc.EnsureSticker(context.Background(), 8, 1, "")
	requireAppErr(t, err, apperr.ErrFileNotFound)
}

func TestRetryStickerOnlyForFailed(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		2: newStickerTask(1, 2),
	}}
	svc, _, _, _ := newTestService(repo)

	_, err := svc.RetrySticker(context.Background(), 7, 2)
	requireAppErr(t, err, apperr.ErrFoodStickerNotFailed)

	repo.files[2].Status = model.StatusFailed
	repo.files[2].ErrorKey = apperr.ErrFoodStickerRenderFailed.Key
	view, err := svc.RetrySticker(context.Background(), 7, 2)
	require.NoError(t, err)
	require.Equal(t, model.StatusPending, view.Status)
	require.Empty(t, repo.files[2].ErrorKey)
}

func TestEnsureStickerEnforcesDailyQuota(t *testing.T) {
	repo := &fakeRepo{
		files: map[uint64]*model.File{
			1: {ID: 1, OwnerUserID: 7, Kind: model.KindImage, Purpose: model.PurposeFoodImage,
				Variant: model.VariantOriginal, Status: model.StatusReady},
		},
		stickerCount: 1,
	}
	svc, _, _, _ := newTestService(repo)
	svc.stickerDailyLimit = 1

	_, err := svc.EnsureSticker(context.Background(), 7, 1, model.StickerStylePixel)
	requireAppErr(t, err, apperr.ErrFoodStickerQuotaExceeded)
}
