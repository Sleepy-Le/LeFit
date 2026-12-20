package ratelimit

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	redisclient "lefit/backend/internal/platform/redis"
)

func testClient(t *testing.T) *goredis.Client {
	t.Helper()
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("LEFIT_REDIS_URL is not set")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestSlidingWindowAndRetryAfter(t *testing.T) {
	client := testClient(t)
	limiter := New(client)
	key := "test:" + uuid.NewString()
	t.Cleanup(func() { client.Del(context.Background(), keyPrefix+key+":window") })

	first, err := limiter.Allow(context.Background(), key, 2, 2*time.Second, 0)
	require.NoError(t, err)
	require.True(t, first.Allowed)

	second, err := limiter.Allow(context.Background(), key, 2, 2*time.Second, 0)
	require.NoError(t, err)
	require.True(t, second.Allowed)

	third, err := limiter.Allow(context.Background(), key, 2, 2*time.Second, 0)
	require.NoError(t, err)
	require.False(t, third.Allowed)
	require.Greater(t, third.RetryAfter, time.Duration(0))
	require.LessOrEqual(t, third.RetryAfter, 2*time.Second)
}

func TestLockOutlastsWindow(t *testing.T) {
	client := testClient(t)
	limiter := New(client)
	key := "test-lock:" + uuid.NewString()
	t.Cleanup(func() {
		client.Del(context.Background(), keyPrefix+key+":window", keyPrefix+key+":lock")
	})

	first, err := limiter.Allow(context.Background(), key, 1, 100*time.Millisecond, 300*time.Millisecond)
	require.NoError(t, err)
	require.True(t, first.Allowed)

	second, err := limiter.Allow(context.Background(), key, 1, 100*time.Millisecond, 300*time.Millisecond)
	require.NoError(t, err)
	require.False(t, second.Allowed)
	require.Greater(t, second.RetryAfter, 200*time.Millisecond)

	time.Sleep(150 * time.Millisecond)
	stillLocked, err := limiter.Allow(context.Background(), key, 1, 100*time.Millisecond, 300*time.Millisecond)
	require.NoError(t, err)
	require.False(t, stillLocked.Allowed)

	time.Sleep(200 * time.Millisecond)
	afterLock, err := limiter.Allow(context.Background(), key, 1, 100*time.Millisecond, 300*time.Millisecond)
	require.NoError(t, err)
	require.True(t, afterLock.Allowed)
}

func TestDailyReserveAndRelease(t *testing.T) {
	client := testClient(t)
	limiter := New(client)
	key := "test-daily:" + uuid.NewString()
	t.Cleanup(func() { client.Del(context.Background(), keyPrefix+key) })

	first, err := limiter.ReserveDaily(context.Background(), key, 60, 100, time.Minute)
	require.NoError(t, err)
	require.True(t, first.Allowed)

	second, err := limiter.ReserveDaily(context.Background(), key, 50, 100, time.Minute)
	require.NoError(t, err)
	require.False(t, second.Allowed)

	require.NoError(t, limiter.ReleaseDaily(context.Background(), key, 60))
	third, err := limiter.ReserveDaily(context.Background(), key, 40, 100, time.Minute)
	require.NoError(t, err)
	require.True(t, third.Allowed)
}

func TestConcurrentBudgets(t *testing.T) {
	client := testClient(t)
	l := New(client)
	key := uuid.NewString()
	ctx, cancel := context.WithCancel(context.Background())
	slots := Bucket{key, 3, time.Minute, true}
	var wg sync.WaitGroup
	admitted := make(chan Admission, 32)
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, err := l.Acquire(ctx, slots, Bucket{key + ":total", 4, time.Minute, false})
			if err != nil {
				t.Error(err)
				return
			}
			if a.Blocked == "" {
				admitted <- a
			} else if a.RetryAfter <= 0 {
				t.Error("missing wait")
			}
		}()
	}
	wg.Wait()
	close(admitted)
	cancel()
	require.Len(t, admitted, 3)
	for a := range admitted {
		a.Release()
		a.Release()
	}
	a, err := l.Acquire(context.Background(), slots, Bucket{key + ":total", 4, time.Minute, false})
	require.NoError(t, err)
	require.Empty(t, a.Blocked)
	a.Release()
	a, err = l.Acquire(context.Background(), slots, Bucket{key + ":total", 4, time.Minute, false})
	require.NoError(t, err)
	require.Equal(t, key+":total", a.Blocked)
	t.Log("32 concurrent, 3 admitted, cancellation released all, fourth charged once")
}
