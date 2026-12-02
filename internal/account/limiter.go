package account

import (
	"sync"
	"time"
)

const (
	rateLimitAttempts = 5
	rateLimitWindow   = 15 * time.Minute
	rateLimitIdleGC   = 30 * time.Minute
)

// Limiter is a per-process in-memory rate limiter for signup/login.
// Keys are remote IP addresses and normalized emails. It is not shared
// across processes or hosts.
type Limiter struct {
	mu      sync.Mutex
	entries map[string]*limitEntry
	now     func() time.Time
	stop    chan struct{}
}

type limitEntry struct {
	count       int
	windowStart time.Time
	lastSeen    time.Time
}

// NewLimiter starts a background goroutine that evicts idle keys.
func NewLimiter() *Limiter {
	return NewLimiterWithClock(time.Now)
}

// NewLimiterWithClock is like NewLimiter but uses now for tests.
func NewLimiterWithClock(now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	l := &Limiter{
		entries: map[string]*limitEntry{},
		now:     now,
		stop:    make(chan struct{}),
	}
	go l.evictLoop()
	return l
}

// Allow reports whether key may proceed. On denial it returns how long to wait.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e, ok := l.entries[key]
	if !ok || now.Sub(e.windowStart) >= rateLimitWindow {
		l.entries[key] = &limitEntry{count: 1, windowStart: now, lastSeen: now}
		return true, 0
	}
	e.lastSeen = now
	if e.count >= rateLimitAttempts {
		retry := rateLimitWindow - now.Sub(e.windowStart)
		if retry < 0 {
			retry = 0
		}
		return false, retry
	}
	e.count++
	return true, 0
}

// Stop ends the eviction goroutine. Safe to call once.
func (l *Limiter) Stop() {
	select {
	case <-l.stop:
	default:
		close(l.stop)
	}
}

func (l *Limiter) evictLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			l.evictIdle()
		}
	}
}

func (l *Limiter) evictIdle() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for key, e := range l.entries {
		if now.Sub(e.lastSeen) >= rateLimitIdleGC {
			delete(l.entries, key)
		}
	}
}
