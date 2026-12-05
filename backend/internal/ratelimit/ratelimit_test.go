package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := New(1, 2, 2)
	l.now = func() time.Time { return now }
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("burst not enforced")
	}
	if !l.Allow("b") || l.Allow("c") {
		t.Fatal("key cap not enforced")
	}
	now = now.Add(time.Minute)
	if !l.Allow("c") || !l.Allow("a") {
		t.Fatal("refill or eviction failed")
	}
}
