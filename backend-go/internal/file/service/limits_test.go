package service

import (
	"context"
	"errors"
	redisclient "lefit/backend/internal/platform/redis"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/file/dto"
	"lefit/backend/internal/platform/ratelimit"
)

func TestLimitsPresignWindowAndUserIsolation(t *testing.T) {
	current := time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC)
	limits := newLimits(30, 300, 200<<20, func() time.Time { return current })

	for i := 0; i < 30; i++ {
		require.True(t, limits.AllowPresign(7), "request %d should be allowed", i+1)
	}
	require.False(t, limits.AllowPresign(7))
	require.True(t, limits.AllowPresign(8))

	current = current.Add(61 * time.Minute)
	require.True(t, limits.AllowPresign(7))
}

func TestLimitsSignURLWindow(t *testing.T) {
	current := time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC)
	limits := newLimits(30, 2, 200<<20, func() time.Time { return current })

	require.True(t, limits.AllowSignURL(7))
	require.True(t, limits.AllowSignURL(7))
	require.False(t, limits.AllowSignURL(7))
	require.True(t, limits.AllowSignURL(8))
}

func TestLimitsDailyQuotaReserveReleaseAndReset(t *testing.T) {
	current := time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC)
	limits := newLimits(30, 300, 100, func() time.Time { return current })

	require.True(t, limits.ReserveDaily(7, 60))
	require.False(t, limits.ReserveDaily(7, 50))
	require.True(t, limits.ReserveDaily(7, 40))
	require.False(t, limits.ReserveDaily(7, 1))

	limits.ReleaseDaily(7, 40)
	require.True(t, limits.ReserveDaily(7, 40))
	require.False(t, limits.ReserveDaily(7, 1))

	current = current.Add(24 * time.Hour)
	require.True(t, limits.ReserveDaily(7, 100))
}

func TestPresignEnforcesRateLimit(t *testing.T) {
	repo := &fakeRepo{}
	svc, _, _, _ := newTestService(repo)
	svc.limits = newLimits(1, 300, 200<<20, func() time.Time { return fixedNow })
	request := dto.PresignRequest{
		Purpose:     PurposeEquipmentImage,
		Filename:    "photo.png",
		SizeBytes:   512,
		ContentType: "image/png",
	}

	_, err := svc.Presign(context.Background(), 7, request)
	require.NoError(t, err)

	_, err = svc.Presign(context.Background(), 7, request)
	requireAppErr(t, err, apperr.ErrFilePresignLimit)
	require.Len(t, repo.files, 1)
}

func TestPresignEnforcesDailyQuota(t *testing.T) {
	repo := &fakeRepo{}
	svc, _, _, _ := newTestService(repo)
	svc.limits = newLimits(30, 300, 100, func() time.Time { return fixedNow })

	_, err := svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeFoodImage,
		Filename:    "meal.jpg",
		SizeBytes:   60,
		ContentType: "image/jpeg",
	})
	require.NoError(t, err)

	_, err = svc.Presign(context.Background(), 7, dto.PresignRequest{
		Purpose:     PurposeFoodImage,
		Filename:    "meal2.jpg",
		SizeBytes:   60,
		ContentType: "image/jpeg",
	})
	requireAppErr(t, err, apperr.ErrFilePresignLimit)
	require.Len(t, repo.files, 1)
}

func TestPresignUsesRedisLimiterAndPropagatesRetryAfter(t *testing.T) {
	repo := &fakeRepo{}
	svc, _, _, _ := newTestService(repo)
	limiter := &fakeRateLimiter{allow: false, retry: 2 * time.Minute}
	svc.rateLimiter = limiter
	request := dto.PresignRequest{
		Purpose:     PurposeEquipmentImage,
		Filename:    "photo.png",
		SizeBytes:   512,
		ContentType: "image/png",
	}

	_, err := svc.Presign(context.Background(), 7, request)
	var appErr *apperr.Error
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperr.ErrFilePresignLimit.Key, appErr.Key)
	require.Equal(t, 2*time.Minute, appErr.RetryAfter)

	limiter.allow = true
	limiter.daily = false
	_, err = svc.Presign(context.Background(), 7, request)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, 2*time.Minute, appErr.RetryAfter)

	limiter.daily = true
	_, err = svc.Presign(context.Background(), 7, request)
	require.NoError(t, err)
	require.Len(t, repo.files, 1)
}

type fakeRateLimiter struct {
	allow bool
	daily bool
	retry time.Duration
}

func (f *fakeRateLimiter) Acquire(context.Context, ...ratelimit.Bucket) (ratelimit.Admission, error) {
	if !f.allow {
		return ratelimit.Admission{Blocked: "test", RetryAfter: f.retry}, nil
	}
	return ratelimit.Admission{Release: func() {}}, nil
}

func (f *fakeRateLimiter) ReserveDaily(
	context.Context,
	string,
	int64,
	int64,
	time.Duration,
) (ratelimit.Result, error) {
	return ratelimit.Result{Allowed: f.daily, RetryAfter: f.retry}, nil
}

func (f *fakeRateLimiter) ReleaseDaily(context.Context, string, int64) error {
	return nil
}

func TestFileGlobalDailyRedis(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("isolated Redis required")
	}
	ctx := context.Background()
	client, err := redisclient.New(ctx, redisclient.Options{URL: url})
	require.NoError(t, err)
	defer client.Close()
	repo := &fakeRepo{}
	s, store, _, _ := newTestService(repo)
	s.rateLimiter = ratelimit.New(client)
	s.globalDailyQuotaBytes = 100
	uid := uint64(time.Now().UnixNano())
	day := time.Date(2200+int(uid%5000), time.Month(1+uid/5000%12), 1+int(uid/60000%27), 12, 0, 0, 0, stickerQuotaLocation)
	s.now = func() time.Time { return day }
	req := dto.PresignRequest{Purpose: PurposeEquipmentImage, Filename: "x.jpg", SizeBytes: 60, ContentType: "image/jpeg"}
	store.assumeErr = errors.New("offline")
	_, err = s.Presign(ctx, uid, req)
	requireAppErr(t, err, apperr.ErrFileStorageUnavailable)
	store.assumeErr = nil
	_, err = s.Presign(ctx, uid, req)
	require.NoError(t, err)
	store.assumedKey = ""
	_, err = s.Presign(ctx, uid+1, req)
	requireAppErr(t, err, apperr.ErrFilePresignLimit)
	require.Empty(t, store.assumedKey)
	require.Len(t, repo.files, 1)
	require.EqualValues(t, 0, client.Exists(ctx, "lefit:rl:"+dailyQuotaKey(uid+1, day)).Val())
	require.Equal(t, "60", client.Get(ctx, "lefit:rl:"+dailyQuotaKey(0, day)).Val())
	day = day.AddDate(0, 0, 1)
	_, err = s.Presign(ctx, uid+1, req)
	require.NoError(t, err)
}
