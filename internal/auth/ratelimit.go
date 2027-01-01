package auth

import (
	"sync"
	"time"
)

// LoginLimiter throttles failed logins per client IP. It complements the
// per-account lockout in Service.Login: the account lock stops password
// guessing against one user, this stops spraying across many usernames.
type LoginLimiter struct {
	mu      sync.Mutex
	entries map[string]*loginEntry

	Max    int           // failed attempts allowed inside Window
	Window time.Duration // sliding window for counting failures
	Block  time.Duration // how long an IP stays blocked once Max is hit
}

type loginEntry struct {
	fails   int
	first   time.Time
	last    time.Time
	blocked time.Time // non-zero while blocked
}

// NewLoginLimiter returns a limiter allowing max failures per window, then
// blocking the IP for block.
func NewLoginLimiter(max int, window, block time.Duration) *LoginLimiter {
	if max <= 0 {
		max = 10
	}
	if window <= 0 {
		window = 15 * time.Minute
	}
	if block <= 0 {
		block = 15 * time.Minute
	}
	return &LoginLimiter{
		entries: make(map[string]*loginEntry),
		Max:     max,
		Window:  window,
		Block:   block,
	}
}

// Allowed reports whether ip may attempt a login now. When it may not, wait is
// the remaining block duration.
func (l *LoginLimiter) Allowed(ip string) (bool, time.Duration) {
	if l == nil || ip == "" {
		return true, 0
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	e := l.entries[ip]
	if e == nil {
		return true, 0
	}
	if !e.blocked.IsZero() {
		if now.Before(e.blocked) {
			return false, time.Until(e.blocked)
		}
		delete(l.entries, ip)
		return true, 0
	}
	// Window expired → start fresh.
	if now.Sub(e.first) > l.Window {
		delete(l.entries, ip)
	}
	return true, 0
}

// Fail records one failed attempt for ip and blocks it once Max is reached.
func (l *LoginLimiter) Fail(ip string) {
	if l == nil || ip == "" {
		return
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	e := l.entries[ip]
	if e == nil || now.Sub(e.first) > l.Window {
		l.entries[ip] = &loginEntry{fails: 1, first: now, last: now}
		l.sweepLocked(now)
		return
	}
	e.fails++
	e.last = now
	if e.fails >= l.Max {
		e.blocked = now.Add(l.Block)
		e.fails = 0
	}
}

// Succeed clears the failure counter for ip.
func (l *LoginLimiter) Succeed(ip string) {
	if l == nil || ip == "" {
		return
	}
	l.mu.Lock()
	delete(l.entries, ip)
	l.mu.Unlock()
}

// sweepLocked drops stale entries so the map cannot grow without bound.
// Called with l.mu held.
func (l *LoginLimiter) sweepLocked(now time.Time) {
	if len(l.entries) < 512 {
		return
	}
	horizon := l.Window
	if l.Block > horizon {
		horizon = l.Block
	}
	for k, e := range l.entries {
		if e.blocked.IsZero() && now.Sub(e.last) > horizon {
			delete(l.entries, k)
		}
	}
}
