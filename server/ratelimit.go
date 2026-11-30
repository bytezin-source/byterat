package main

import (
	"sync"
	"time"
)

// ipLimiter is a fixed-window per-IP limiter. State is pruned on every call so
// a spoofed-IP scan cannot grow the map without bound.
type ipLimiter struct {
	mu        sync.Mutex
	hits      map[string]windowHit
	limit     int
	window    time.Duration
	lastSweep time.Time
}

type windowHit struct {
	start time.Time
	count int
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{hits: make(map[string]windowHit), limit: limit, window: window}
}

// allow reports whether ip may proceed and records the hit when it may.
func (l *ipLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	// Sweep at most once a minute unless the map grew past the cap; keeps the
	// hot path O(1) for repeat IPs while still bounding memory.
	if now.Sub(l.lastSweep) > l.window || len(l.hits) > 8192 {
		for k, h := range l.hits {
			if now.Sub(h.start) > l.window {
				delete(l.hits, k)
			}
		}
		for k := range l.hits {
			if len(l.hits) <= 8192 {
				break
			}
			delete(l.hits, k)
		}
		l.lastSweep = now
	}
	h := l.hits[ip]
	if h.start.IsZero() || now.Sub(h.start) > l.window {
		h = windowHit{start: now}
	}
	if h.count >= l.limit {
		l.hits[ip] = h
		return false
	}
	h.count++
	l.hits[ip] = h
	return true
}

// reset clears the state; used by tests.
func (l *ipLimiter) reset() {
	l.mu.Lock()
	l.hits = make(map[string]windowHit)
	l.mu.Unlock()
}
