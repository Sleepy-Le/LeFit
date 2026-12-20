package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/file/model"
	"lefit/backend/internal/platform/ossstore"
)

func TestCleanupPendingExpiresOnlyOldPendingFiles(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {
			ID:          1,
			OwnerUserID: 7,
			ObjectKey:   "dev/7/old.png",
			Status:      model.StatusPending,
			CreatedAt:   fixedNow.Add(-2 * time.Hour),
		},
		2: {
			ID:          2,
			OwnerUserID: 7,
			ObjectKey:   "dev/7/new.png",
			Status:      model.StatusPending,
			CreatedAt:   fixedNow.Add(-10 * time.Minute),
		},
		3: {
			ID:          3,
			OwnerUserID: 7,
			ObjectKey:   "dev/7/ready.png",
			Status:      model.StatusReady,
			CreatedAt:   fixedNow.Add(-2 * time.Hour),
		},
	}}
	svc, store, _, _ := newTestService(repo)

	count, err := svc.CleanupPending(context.Background())

	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.ElementsMatch(t, []string{"dev/7/old.png"}, store.deletedKeys)
	require.Equal(t, model.StatusExpired, repo.files[1].Status)
	require.Equal(t, model.StatusPending, repo.files[2].Status)
	require.Equal(t, model.StatusReady, repo.files[3].Status)
}

func TestCleanupPendingKeepsObjectWhenDeleteFails(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {
			ID:          1,
			OwnerUserID: 7,
			ObjectKey:   "dev/7/old.png",
			Status:      model.StatusPending,
			CreatedAt:   fixedNow.Add(-2 * time.Hour),
		},
	}}
	svc, store, _, _ := newTestService(repo)
	store.deleteErr = errors.New("oss unavailable")

	count, err := svc.CleanupPending(context.Background())

	require.NoError(t, err)
	require.Equal(t, 0, count)
	require.Equal(t, model.StatusPending, repo.files[1].Status)
}

func TestCleanupPendingMarksExpiredWhenObjectMissing(t *testing.T) {
	repo := &fakeRepo{files: map[uint64]*model.File{
		1: {
			ID:          1,
			OwnerUserID: 7,
			ObjectKey:   "dev/7/old.png",
			Status:      model.StatusPending,
			CreatedAt:   fixedNow.Add(-2 * time.Hour),
		},
	}}
	svc, store, _, _ := newTestService(repo)
	store.deleteErr = ossstore.ErrObjectNotFound

	count, err := svc.CleanupPending(context.Background())

	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, model.StatusExpired, repo.files[1].Status)
}

func TestSignURLEnforcesRateLimit(t *testing.T) {
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	uploaded := presignImage(t, svc, repo, store, 512)
	repo.files[uploaded.FileID].Status = model.StatusReady
	store.signedURL = "https://example.com/signed"
	svc.limits = newLimits(30, 1, 200<<20, func() time.Time { return fixedNow })

	_, err := svc.SignURL(context.Background(), 7, uploaded.FileID, false, time.Minute)
	require.NoError(t, err)

	_, err = svc.SignURL(context.Background(), 7, uploaded.FileID, false, time.Minute)
	requireAppErr(t, err, apperr.ErrFilePresignLimit)
}
