package ratelimit

import (
	"sync"
	"time"
)

type bucket struct {
	tokens float64
	last   time.Time
}

type Limiter struct {
	mu        sync.Mutex
	buckets   map[string]*bucket
	perSecond float64
	burst     float64
	now       func() time.Time
}

func New(perMinute, burst int) *Limiter {
	return newWithClock(perMinute, burst, time.Now)
}

func newWithClock(perMinute, burst int, now func() time.Time) *Limiter {
	if perMinute < 1 {
		perMinute = 1
	}
	if burst < 1 {
		burst = perMinute
	}
	return &Limiter{
		buckets:   map[string]*bucket{},
		perSecond: float64(perMinute) / 60,
		burst:     float64(burst),
		now:       now,
	}
}

// Allow reports whether the key may proceed and, when it may not, how many
// seconds until the next token.
func (l *Limiter) Allow(key string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	} else {
		b.tokens += now.Sub(b.last).Seconds() * l.perSecond
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}
	l.sweep(now)
	if b.tokens < 1 {
		wait := int((1 - b.tokens) / l.perSecond)
		if wait < 1 {
			wait = 1
		}
		return false, wait
	}
	b.tokens--
	return true, 0
}

func (l *Limiter) sweep(now time.Time) {
	if len(l.buckets) < 1024 {
		return
	}
	full := l.burst / l.perSecond
	for key, b := range l.buckets {
		if now.Sub(b.last).Seconds() > full*2 {
			delete(l.buckets, key)
		}
	}
}
