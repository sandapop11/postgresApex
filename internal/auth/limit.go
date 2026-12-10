package auth

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrTooManyAttempts is returned by Login when the client IP or the account
// has failed too often recently (HTTP 429).
var ErrTooManyAttempts = errors.New("too many login attempts; try again later")

// Limiter caps how many password hash/verify operations run at once: each
// argon2id call allocates 64 MiB, so unbounded concurrent logins could
// exhaust memory.
type Limiter struct {
	sem chan struct{}
}

// NewLimiter allows n concurrent operations (n < 1 means 1).
func NewLimiter(n int) *Limiter {
	return &Limiter{sem: make(chan struct{}, max(n, 1))}
}

// Do runs fn when a slot is free, or returns ctx.Err() if ctx ends first.
func (l *Limiter) Do(ctx context.Context, fn func()) error {
	select {
	case l.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-l.sem }()
	fn()
	return nil
}

// Throttle counts failed logins per client IP and per account (workspace +
// username) in fixed windows; once a counter reaches its limit, further
// attempts are refused until the window ends. In memory, per process.
type Throttle struct {
	Window     time.Duration
	MaxPerIP   int
	MaxPerUser int

	mu        sync.Mutex
	ip, user  map[string]*window
	lastSweep time.Time
	now       func() time.Time
}

type window struct {
	start time.Time
	n     int
}

// NewThrottle allows maxPerIP failures per IP and maxPerUser failures per
// account within each window.
func NewThrottle(win time.Duration, maxPerIP, maxPerUser int) *Throttle {
	return &Throttle{Window: win, MaxPerIP: maxPerIP, MaxPerUser: maxPerUser,
		ip: map[string]*window{}, user: map[string]*window{}, now: time.Now}
}

// count returns the failures recorded for key in the current window.
func (t *Throttle) count(m map[string]*window, key string, now time.Time) int {
	w := m[key]
	if w == nil || now.Sub(w.start) >= t.Window {
		return 0
	}
	return w.n
}

// Allow reports whether a login attempt from ip for account may proceed.
func (t *Throttle) Allow(ip, account string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	return t.count(t.ip, ip, now) < t.MaxPerIP && t.count(t.user, account, now) < t.MaxPerUser
}

// Fail records a failed attempt.
func (t *Throttle) Fail(ip, account string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	t.sweep(now)
	for _, e := range []struct {
		m   map[string]*window
		key string
	}{{t.ip, ip}, {t.user, account}} {
		w := e.m[e.key]
		if w == nil || now.Sub(w.start) >= t.Window {
			w = &window{start: now}
			e.m[e.key] = w
		}
		w.n++
	}
}

// Success clears the account's failure count (not the IP's).
func (t *Throttle) Success(account string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.user, account)
}

// sweep drops expired windows, at most once per window.
func (t *Throttle) sweep(now time.Time) {
	if now.Sub(t.lastSweep) < t.Window {
		return
	}
	t.lastSweep = now
	for _, m := range []map[string]*window{t.ip, t.user} {
		for k, w := range m {
			if now.Sub(w.start) >= t.Window {
				delete(m, k)
			}
		}
	}
}
