package ratelimit

import (
	"testing"
	"time"
)

func TestBurstThenRefill(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := newWithClock(60, 2, func() time.Time { return now })

	if ok, _ := limiter.Allow("ip"); !ok {
		t.Fatal("first request denied")
	}
	if ok, _ := limiter.Allow("ip"); !ok {
		t.Fatal("second request denied")
	}
	ok, retry := limiter.Allow("ip")
	if ok || retry < 1 {
		t.Fatalf("expected denial with retry: ok=%v retry=%d", ok, retry)
	}

	now = now.Add(time.Second)
	if ok, _ := limiter.Allow("ip"); !ok {
		t.Fatal("token did not refill")
	}
}

func TestKeysAreIsolated(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := newWithClock(60, 1, func() time.Time { return now })
	if ok, _ := limiter.Allow("a"); !ok {
		t.Fatal("a denied")
	}
	if ok, _ := limiter.Allow("b"); !ok {
		t.Fatal("b should have its own bucket")
	}
	if ok, _ := limiter.Allow("a"); ok {
		t.Fatal("a should be exhausted")
	}
}
