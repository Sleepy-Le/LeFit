package cache

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	redisclient "lefit/backend/internal/platform/redis"
)

func testCache(t *testing.T) *Cache {
	t.Helper()
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("LEFIT_REDIS_URL is not set")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return New(client)
}

func TestGetOrLoadCachesAndSingleflights(t *testing.T) {
	c := testCache(t)
	key := "lefit:test:cache:" + uuid.NewString()
	t.Cleanup(func() { _ = c.Delete(context.Background(), key) })

	var loads atomic.Int64
	load := func(context.Context) (string, error) {
		loads.Add(1)
		time.Sleep(20 * time.Millisecond)
		return "value", nil
	}

	var wait sync.WaitGroup
	results := make([]string, 20)
	for i := range results {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			value, err := GetOrLoad(context.Background(), c, key, time.Minute, load)
			require.NoError(t, err)
			results[index] = value
		}(i)
	}
	wait.Wait()

	require.EqualValues(t, 1, loads.Load())
	for _, value := range results {
		require.Equal(t, "value", value)
	}

	value, err := GetOrLoad(context.Background(), c, key, time.Minute, load)
	require.NoError(t, err)
	require.Equal(t, "value", value)
	require.EqualValues(t, 1, loads.Load())
}

func TestDeleteAndTTL(t *testing.T) {
	c := testCache(t)
	key := "lefit:test:cache:" + uuid.NewString()
	t.Cleanup(func() { _ = c.Delete(context.Background(), key) })

	require.NoError(t, c.SetJSON(context.Background(), key, map[string]string{"a": "b"}, time.Minute))
	var value map[string]string
	hit, err := c.GetJSON(context.Background(), key, &value)
	require.NoError(t, err)
	require.True(t, hit)
	require.Equal(t, "b", value["a"])

	require.NoError(t, c.Delete(context.Background(), key))
	hit, err = c.GetJSON(context.Background(), key, &value)
	require.NoError(t, err)
	require.False(t, hit)

	require.NoError(t, c.SetJSON(context.Background(), key, "short", 20*time.Millisecond))
	time.Sleep(40 * time.Millisecond)
	var short string
	hit, err = c.GetJSON(context.Background(), key, &short)
	require.NoError(t, err)
	require.False(t, hit)
}
