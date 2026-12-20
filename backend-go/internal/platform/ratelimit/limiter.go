package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const keyPrefix = "lefit:rl:"

type Result struct {
	Allowed    bool
	RetryAfter time.Duration
}

type Limiter struct {
	clock  func() time.Time
	client *goredis.Client
}

func New(client *goredis.Client) *Limiter {
	return &Limiter{client: client}
}

// WithClock overrides window scoring for tests. Redis owns key and lock expiry.
func (l *Limiter) WithClock(now func() time.Time) *Limiter {
	return &Limiter{client: l.client, clock: now}
}

var allowScript = goredis.NewScript(`
local lock_ms = tonumber(ARGV[5])
if lock_ms > 0 then
  local ttl = redis.call('PTTL', KEYS[2])
  if ttl > 0 then
    return {0, ttl}
  end
end

local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, now - window)
local count = redis.call('ZCARD', KEYS[1])
if count >= limit then
  local retry = window
  local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
  if oldest[2] then
    retry = tonumber(oldest[2]) + window - now
  end
  if retry < 1 then
    retry = 1
  end
  if lock_ms > 0 then
    redis.call('SET', KEYS[2], '1', 'PX', math.max(lock_ms, retry), 'NX')
    local lock_ttl = redis.call('PTTL', KEYS[2])
    if lock_ttl > 0 then
      return {0, lock_ttl}
    end
  end
  return {0, retry}
end

redis.call('ZADD', KEYS[1], now, ARGV[4])
redis.call('PEXPIRE', KEYS[1], window)
return {1, 0}
`)

var reserveDailyScript = goredis.NewScript(`
local current = tonumber(redis.call('GET', KEYS[1]) or '0')
local amount = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
if amount <= 0 or current + amount > limit then
  local retry = redis.call('PTTL', KEYS[1])
  if retry < 0 then
    retry = 0
  end
  return {0, retry}
end
local next = redis.call('INCRBY', KEYS[1], amount)
if next == amount then
  redis.call('PEXPIRE', KEYS[1], ARGV[3])
end
return {1, 0}
`)

var releaseDailyScript = goredis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then
  return 0
end
local current = tonumber(redis.call('GET', KEYS[1]) or '0')
local amount = tonumber(ARGV[1])
local next = current - amount
if next < 0 then
  next = 0
end
if next == 0 then
  redis.call('DEL', KEYS[1])
else
  local ttl = redis.call('PTTL', KEYS[1])
  if ttl > 0 then
    redis.call('SET', KEYS[1], next, 'PX', ttl)
  else
    redis.call('DEL', KEYS[1])
  end
end
return next
`)

func (l *Limiter) Allow(
	ctx context.Context,
	key string,
	limit int,
	window, lock time.Duration,
) (Result, error) {
	if l == nil || l.client == nil {
		return Result{}, fmt.Errorf("rate limiter is not configured")
	}
	if limit <= 0 || window <= 0 {
		return Result{Allowed: true}, nil
	}
	now := time.Now().UnixMilli()
	if l.clock != nil {
		now = l.clock().UnixMilli()
	}
	member := fmt.Sprintf("%d:%s", now, uuid.NewString())
	values, err := allowScript.Run(
		ctx,
		l.client,
		[]string{keyPrefix + key + ":window", keyPrefix + key + ":lock"},
		now,
		window.Milliseconds(),
		limit,
		member,
		lock.Milliseconds(),
	).Slice()
	if err != nil {
		return Result{}, err
	}
	return resultFromScript(values)
}

// ReserveDaily reserves a fixed amount against a daily quota. The caller owns
// the TTL and is responsible for keying by the fixed Asia/Shanghai day.
func (l *Limiter) ReserveDaily(
	ctx context.Context,
	key string,
	amount, limit int64,
	ttl time.Duration,
) (Result, error) {
	if l == nil || l.client == nil {
		return Result{}, fmt.Errorf("rate limiter is not configured")
	}
	if limit <= 0 || ttl <= 0 {
		return Result{}, fmt.Errorf("daily quota is not configured")
	}
	values, err := reserveDailyScript.Run(
		ctx,
		l.client,
		[]string{keyPrefix + key},
		amount,
		limit,
		ttl.Milliseconds(),
	).Slice()
	if err != nil {
		return Result{}, err
	}
	return resultFromScript(values)
}

func (l *Limiter) ReleaseDaily(ctx context.Context, key string, amount int64) error {
	if l == nil || l.client == nil {
		return fmt.Errorf("rate limiter is not configured")
	}
	if amount <= 0 {
		return nil
	}
	return releaseDailyScript.Run(ctx, l.client, []string{keyPrefix + key}, amount).Err()
}

func resultFromScript(values []any) (Result, error) {
	if len(values) != 2 {
		return Result{}, fmt.Errorf("unexpected rate limit response")
	}
	allowed, ok := values[0].(int64)
	if !ok {
		return Result{}, fmt.Errorf("unexpected rate limit decision")
	}
	retryMS, ok := values[1].(int64)
	if !ok {
		return Result{}, fmt.Errorf("unexpected rate limit retry")
	}
	return Result{
		Allowed:    allowed == 1,
		RetryAfter: time.Duration(retryMS) * time.Millisecond,
	}, nil
}
