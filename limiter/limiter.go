package limiter

import (
	"sync"
	"time"
)

type Limiter interface {
	Allow(apiKey string) bool
}

type FixedWindowLimiter struct {
	mu sync.Mutex
	counts map[string]int
	limit int
	windowSize time.Duration

}

func NewFixedWindowLimiterAPI(limit int) *FixedWindowLimiter {
	limiter := &FixedWindowLimiter{
		counts: make(map[string]int),
		limit: limit,
		windowSize: time.Minute,
	}
	go limiter.startResetWindow()
	return limiter
}

func (r *FixedWindowLimiter) startResetWindow() {
	ticker := time.NewTicker(r.windowSize)

	for range ticker.C {
		r.mu.Lock()
		r.counts = make(map[string]int)
		r.mu.Unlock()
	}
} 

func (r *FixedWindowLimiter) Allow(apiKey string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counts[apiKey]++
	if r.counts[apiKey] > r.limit {
		return false
	}
	return true
}
