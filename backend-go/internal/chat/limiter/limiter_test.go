package limiter

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	redisclient "lefit/backend/internal/platform/redis"
)

func TestSessionLimit(t *testing.T) {
	limiter := New()

	release, err := limiter.Acquire(context.Background(), 1, 1)
	require.NoError(t, err)
	require.NotNil(t, release)

	_, err = limiter.Acquire(context.Background(), 1, 2)
	require.ErrorIs(t, err, ErrSessionBusy)

	release()
	release, err = limiter.Acquire(context.Background(), 1, 2)
	require.NoError(t, err)
	release()
}

func TestUserLimit(t *testing.T) {
	limiter := New()

	releaseOne, err := limiter.Acquire(context.Background(), 1, 1)
	require.NoError(t, err)
	releaseTwo, err := limiter.Acquire(context.Background(), 2, 1)
	require.NoError(t, err)

	_, err = limiter.Acquire(context.Background(), 3, 1)
	require.ErrorIs(t, err, ErrUserBusy)

	releaseOne()
	releaseThree, err := limiter.Acquire(context.Background(), 3, 1)
	require.NoError(t, err)

	releaseTwo()
	releaseThree()
}

func TestReleaseIsIdempotent(t *testing.T) {
	limiter := New()
	release, err := limiter.Acquire(context.Background(), 1, 1)
	require.NoError(t, err)

	release()
	release()

	next, err := limiter.Acquire(context.Background(), 1, 1)
	require.NoError(t, err)
	next()
}

func TestDifferentUsersAreIndependent(t *testing.T) {
	limiter := New()
	releaseOne, err := limiter.Acquire(context.Background(), 1, 1)
	require.NoError(t, err)
	releaseTwo, err := limiter.Acquire(context.Background(), 2, 2)
	require.NoError(t, err)

	releaseOne()
	releaseTwo()
}

func TestRedisSessionAndUserLimits(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("LEFIT_REDIS_URL is not set")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	limiter := NewRedis(client, time.Minute)

	releaseOne, err := limiter.Acquire(context.Background(), 9001, 7001)
	require.NoError(t, err)
	_, err = limiter.Acquire(context.Background(), 9001, 7002)
	require.ErrorIs(t, err, ErrSessionBusy)

	releaseTwo, err := limiter.Acquire(context.Background(), 9002, 7001)
	require.NoError(t, err)
	_, err = limiter.Acquire(context.Background(), 9003, 7001)
	require.ErrorIs(t, err, ErrUserBusy)

	releaseOne()
	releaseTwo()
	releaseThree, err := limiter.Acquire(context.Background(), 9003, 7001)
	require.NoError(t, err)
	releaseThree()
}

func TestRedisStaleReleaseDoesNotClearNewSession(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("LEFIT_REDIS_URL is not set")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	limiter := NewRedis(client, 100*time.Millisecond)

	releaseOld, err := limiter.Acquire(context.Background(), 9101, 7101)
	require.NoError(t, err)
	time.Sleep(150 * time.Millisecond)

	releaseNew, err := limiter.Acquire(context.Background(), 9101, 7102)
	require.NoError(t, err)
	releaseOld()

	_, err = limiter.Acquire(context.Background(), 9101, 7103)
	require.ErrorIs(t, err, ErrSessionBusy)
	releaseNew()
}
