package main

import (
	"testing"
	"time"
)

func TestIPLimiterBlocksAfterLimit(t *testing.T) {
	l := newIPLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		if !l.allow("1.2.3.4") {
			t.Fatalf("hit %d should be allowed", i+1)
		}
	}
	if l.allow("1.2.3.4") {
		t.Fatal("fourth hit should be blocked")
	}
	if !l.allow("5.6.7.8") {
		t.Fatal("another IP must have its own budget")
	}
}

func TestIPLimiterWindowExpires(t *testing.T) {
	l := newIPLimiter(1, 30*time.Millisecond)
	if !l.allow("1.2.3.4") {
		t.Fatal("first hit should be allowed")
	}
	if l.allow("1.2.3.4") {
		t.Fatal("second hit inside the window should be blocked")
	}
	time.Sleep(40 * time.Millisecond)
	if !l.allow("1.2.3.4") {
		t.Fatal("hit after the window should be allowed again")
	}
}

func TestIPLimiterPrunesOldEntries(t *testing.T) {
	l := newIPLimiter(1, 10*time.Millisecond)
	l.allow("a")
	time.Sleep(20 * time.Millisecond)
	l.allow("b")
	if len(l.hits) != 1 {
		t.Fatalf("expired entries should be pruned, got %d", len(l.hits))
	}
}
