package server

import (
	"sync"
	"time"
)

// RateLimiter is a simple per-key sliding window limiter.
type RateLimiter struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	timeline map[string][]time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	if limit <= 0 {
		return nil
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimiter{limit: limit, window: window, timeline: map[string][]time.Time{}}
}

func (r *RateLimiter) Allow(key string) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-r.window)
	events := r.timeline[key]
	kept := events[:0]
	for _, t := range events {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.limit {
		r.timeline[key] = kept
		return false
	}
	kept = append(kept, now)
	r.timeline[key] = kept
	return true
}
