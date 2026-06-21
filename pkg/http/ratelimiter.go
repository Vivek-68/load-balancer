package http

import (
	"sync"
	"time"
)

type bucket struct{
	tokens float64
	lastSeen time.Time
}

type RateLimiter struct{
	buckets map[string]*bucket
	mu sync.Mutex
	maxTokens float64
	rate float64
}

func NewRateLimiter(rate, maxTokens float64) *RateLimiter{
	return &RateLimiter{
		buckets: make(map[string]*bucket),
		rate: rate,
		maxTokens: maxTokens,
	}
}

func (r *RateLimiter) Check(ip string) bool{
	r.mu.Lock()
	defer r.mu.Unlock()
	ipBucket,ok := r.buckets[ip]
	if !ok{
		r.buckets[ip] = &bucket{
			tokens:r.maxTokens-1,
			lastSeen:time.Now(),
		}
		return true
	}else{
		timeElapsed := time.Since(ipBucket.lastSeen).Seconds()
		newTokens := timeElapsed * r.rate
		ipBucket.tokens = min(ipBucket.tokens + newTokens,r.maxTokens)
		ipBucket.lastSeen = time.Now()
		if ipBucket.tokens >= 1{
		ipBucket.tokens -= 1
		return true
		}
	}
	return false
	
}