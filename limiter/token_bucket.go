package limiter

import (
	"sync"
	"time"
)

type ClientBucket struct {
	token float64
	lastRefill time.Time
}

type TokenBucketLimiter struct {
	mu sync.Mutex
	bucket map[string]*ClientBucket
	maxToken float64
	refillRate float64
}

func NewTokenBucketLimiter(maxToken float64, refillRate float64) *TokenBucketLimiter{
	return &TokenBucketLimiter{
		bucket: make(map[string]*ClientBucket),
		maxToken: maxToken,
		refillRate: refillRate,
	}
}

func (tbl *TokenBucketLimiter) Allow(apiKey string) bool {
	tbl.mu.Lock()
	defer tbl.mu.Unlock()
	now := time.Now()

	bucket, exists := tbl.bucket[apiKey]
	if !exists {
		bucket = &ClientBucket{
			token: tbl.maxToken,
			lastRefill: now,
		}
		tbl.bucket[apiKey] = bucket
	}
	elapsed := now.Sub(bucket.lastRefill).Seconds()
	bucket.lastRefill = now

	bucket.token += elapsed * tbl.refillRate

	if bucket.token > tbl.maxToken {
		bucket.token = tbl.maxToken
	}
	
	if bucket.token >= 1.0 {
		bucket.token -= 1.0
		return true
	}
	return false
}