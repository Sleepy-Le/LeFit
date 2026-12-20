package limiter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"lefit/backend/internal/platform/ratelimit"
)

const MaxGenerationsPerUser = 2

var (
	ErrSessionBusy = errors.New("session already generating")
	ErrUserBusy    = errors.New("user generation limit reached")
)

type backend interface {
	acquire(ctx context.Context, sessionID, userID uint64) (func(), error)
}

type Limiter struct {
	backend backend
}

func New() *Limiter {
	return &Limiter{backend: &memoryBackend{
		sessions: make(map[uint64]struct{}),
		users:    make(map[uint64]int),
	}}
}

func NewRedis(client *goredis.Client, ttl time.Duration, capacity ...int) *Limiter {
	if ttl <= 0 {
		ttl = 65 * time.Minute
	}
	global := 8
	if len(capacity) > 0 {
		global = capacity[0]
	}
	return &Limiter{backend: &redisBackend{ratelimit.New(client), ttl, global}}
}

func (l *Limiter) Acquire(ctx context.Context, sessionID, userID uint64) (func(), error) {
	if l == nil || l.backend == nil {
		return nil, fmt.Errorf("generation limiter is not configured")
	}
	return l.backend.acquire(ctx, sessionID, userID)
}

type memoryBackend struct {
	mu       sync.Mutex
	sessions map[uint64]struct{}
	users    map[uint64]int
}

func (b *memoryBackend) acquire(_ context.Context, sessionID, userID uint64) (func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, exists := b.sessions[sessionID]; exists {
		return nil, ErrSessionBusy
	}
	if b.users[userID] >= MaxGenerationsPerUser {
		return nil, ErrUserBusy
	}
	b.sessions[sessionID] = struct{}{}
	b.users[userID]++

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			delete(b.sessions, sessionID)
			b.users[userID]--
			if b.users[userID] == 0 {
				delete(b.users, userID)
			}
		})
	}, nil
}

type redisBackend struct {
	limits *ratelimit.Limiter
	ttl    time.Duration
	global int
}

func (b *redisBackend) acquire(ctx context.Context, sessionID, userID uint64) (func(), error) {
	session := "chat:session:" + strconv.FormatUint(sessionID, 10)
	a, err := b.limits.Acquire(ctx,
		ratelimit.Bucket{Key: session, Limit: 1, TTL: b.ttl, Lease: true},
		ratelimit.Bucket{Key: "chat:user:" + strconv.FormatUint(userID, 10), Limit: MaxGenerationsPerUser, TTL: b.ttl, Lease: true},
		ratelimit.Bucket{Key: "chat:active", Limit: b.global, TTL: b.ttl, Lease: true})
	if err != nil {
		return nil, err
	}
	if a.Blocked == session {
		return nil, ErrSessionBusy
	}
	if a.Blocked != "" {
		return nil, ErrUserBusy
	}
	return a.Release, nil
}
