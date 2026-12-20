package service

import (
	"sync"
	"time"
)

const rateWindow = time.Hour

var quotaLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

type dailyUsage struct {
	day   string
	bytes int64
}

type Limits struct {
	mu              sync.Mutex
	presign         map[uint64][]time.Time
	signURL         map[uint64][]time.Time
	daily           map[uint64]dailyUsage
	presignLimit    int
	signURLLimit    int
	dailyQuotaBytes int64
	now             func() time.Time
}

func newLimits(
	presignLimit, signURLLimit int,
	dailyQuotaBytes int64,
	now func() time.Time,
) *Limits {
	if now == nil {
		now = time.Now
	}
	return &Limits{
		presign:         make(map[uint64][]time.Time),
		signURL:         make(map[uint64][]time.Time),
		daily:           make(map[uint64]dailyUsage),
		presignLimit:    presignLimit,
		signURLLimit:    signURLLimit,
		dailyQuotaBytes: dailyQuotaBytes,
		now:             now,
	}
}

func (l *Limits) AllowPresign(userID uint64) bool {
	return l.allow(l.presign, userID, l.presignLimit)
}

func (l *Limits) AllowSignURL(userID uint64) bool {
	return l.allow(l.signURL, userID, l.signURLLimit)
}

func (l *Limits) allow(bucket map[uint64][]time.Time, userID uint64, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-rateWindow)
	events := bucket[userID]
	kept := events[:0]
	for _, event := range events {
		if event.After(cutoff) {
			kept = append(kept, event)
		}
	}
	if len(kept) >= limit {
		bucket[userID] = kept
		return false
	}
	kept = append(kept, now)
	bucket[userID] = kept
	return true
}

func (l *Limits) ReserveDaily(userID uint64, bytes int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	day := l.now().In(quotaLocation).Format("2006-01-02")
	usage := l.daily[userID]
	if usage.day != day {
		usage = dailyUsage{day: day}
	}
	if bytes <= 0 || usage.bytes+bytes > l.dailyQuotaBytes {
		l.daily[userID] = usage
		return false
	}
	usage.bytes += bytes
	l.daily[userID] = usage
	return true
}

func (l *Limits) ReleaseDaily(userID uint64, bytes int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	day := l.now().In(quotaLocation).Format("2006-01-02")
	usage := l.daily[userID]
	if usage.day != day || bytes <= 0 {
		return
	}
	usage.bytes -= bytes
	if usage.bytes < 0 {
		usage.bytes = 0
	}
	l.daily[userID] = usage
}
