package ratelimit

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Windows retain admissions until expiry. Leases also permit early release.
type Bucket struct {
	Key   string
	Limit int
	TTL   time.Duration
	Lease bool
}

// Check every dimension before charging any of them.
var admit = redis.NewScript(`
local clock = redis.call('TIME')
local now = clock[1]*1000 + math.floor(clock[2]/1000)
if tonumber(ARGV[2*#KEYS+2])>0 then now=tonumber(ARGV[2*#KEYS+2]) end
local blocked, wait = 0, 0
for i,key in ipairs(KEYS) do
  redis.call('ZREMRANGEBYSCORE',key,'-inf',now)
  local limit = tonumber(ARGV[2*i])
  local count = redis.call('ZCARD',key)
  if count >= limit then
    local expiry = redis.call('ZRANGE',key,count-limit,count-limit,'WITHSCORES')
    local remaining = tonumber(expiry[2])-now
    if remaining > wait then blocked,wait = i,remaining end
  end
end
if blocked > 0 then return {blocked,wait} end
for i,key in ipairs(KEYS) do
  local ttl = tonumber(ARGV[2*i+1])
  redis.call('ZADD',key,now+ttl,ARGV[1])
  if redis.call('PTTL',key) < ttl then redis.call('PEXPIRE',key,ttl) end
end
return {0,0}
`)
var free = redis.NewScript(`
for _,key in ipairs(KEYS) do redis.call('ZREM',key,ARGV[1]) end
return 1
`)

type Admission struct {
	Blocked    string
	RetryAfter time.Duration
	Release    func()
}

func (l *Limiter) Acquire(ctx context.Context, buckets ...Bucket) (Admission, error) {
	if l == nil || l.client == nil || len(buckets) == 0 {
		return Admission{}, fmt.Errorf("budget missing")
	}
	token := uuid.NewString()
	args := []any{token}
	var keys, leases []string
	for _, b := range buckets {
		if b.Key == "" || b.Limit < 1 || b.TTL < time.Millisecond {
			return Admission{}, fmt.Errorf("invalid budget")
		}
		k := keyPrefix + "budget:" + b.Key
		keys = append(keys, k)
		if b.Lease {
			leases = append(leases, k)
		}
		args = append(args, b.Limit, b.TTL.Milliseconds())
	}
	var now int64
	if l.clock != nil {
		now = l.clock().UnixMilli()
	}
	args = append(args, now)
	result, err := admit.Run(ctx, l.client, keys, args...).Int64Slice()
	if err != nil {
		return Admission{}, err
	}
	if result[0] > 0 {
		b := buckets[result[0]-1]
		wait := time.Duration(result[1]) * time.Millisecond
		if b.Lease {
			wait = min(wait, 3*time.Second)
		}
		return Admission{Blocked: b.Key, RetryAfter: wait}, nil
	}
	return Admission{Release: sync.OnceFunc(func() {
		if len(leases) == 0 {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = free.Run(cleanup, l.client, leases, token).Err()
	})}, nil
}

// Resource shares one policy between HTTP and background consumers.
// Zero per-user rate preserves an existing service-level rate check.
type Resource struct {
	Scope                    string
	User, Global             int
	Window                   time.Duration
	ActiveUser, ActiveGlobal int
	Timeout                  time.Duration
}

func (r Resource) Take(ctx context.Context, l interface {
	Acquire(context.Context, ...Bucket) (Admission, error)
}, uid uint64) (Admission, error) {
	base := r.Scope + ":"
	user := fmt.Sprintf("%s%d", base, uid)
	buckets := []Bucket{{base + "all", r.Global, r.Window, false}}
	if r.User > 0 {
		buckets = append(buckets, Bucket{user, r.User, r.Window, false})
	}
	if r.ActiveGlobal > 0 {
		ttl := r.Timeout + 15*time.Second
		buckets = append(buckets, Bucket{base + "active", r.ActiveGlobal, ttl, true})
		if r.ActiveUser > 0 {
			buckets = append(buckets, Bucket{user + ":active", r.ActiveUser, ttl, true})
		}
	}
	return l.Acquire(ctx, buckets...)
}
