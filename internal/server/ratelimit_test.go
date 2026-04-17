package server

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	r := NewRateLimiter(2, 100*time.Millisecond)
	if !r.Allow("a") || !r.Allow("a") {
		t.Fatal("first two should allow")
	}
	if r.Allow("a") {
		t.Fatal("third should deny")
	}
	if !r.Allow("b") {
		t.Fatal("different key should allow")
	}
	time.Sleep(120 * time.Millisecond)
	if !r.Allow("a") {
		t.Fatal("after window should allow")
	}
}

func TestRateLimiterNil(t *testing.T) {
	var r *RateLimiter
	if !r.Allow("anything") {
		t.Fatal("nil limiter should allow")
	}
}
