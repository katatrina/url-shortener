package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 3 per 3s: one token per second.
var testPolicy = Policy{Name: "test", Limit: 3, Window: 3 * time.Second}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestStore(p Policy) (*MemoryStore, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	s := NewMemoryStore(p)
	s.now = clock.now
	return s, clock
}

func TestMemoryStoreAllowsUpToLimit(t *testing.T) {
	s, _ := newTestStore(testPolicy)

	for i := range 3 {
		if ok, _ := s.Allow("a"); !ok {
			t.Fatalf("request %d denied", i+1)
		}
	}

	ok, wait := s.Allow("a")
	if ok {
		t.Fatal("4th request allowed")
	}
	if wait != time.Second {
		t.Fatalf("retryAfter = %v, want 1s", wait)
	}
}

func TestMemoryStoreRefills(t *testing.T) {
	s, clock := newTestStore(testPolicy)
	for range 3 {
		s.Allow("a")
	}

	clock.advance(time.Second)

	if ok, _ := s.Allow("a"); !ok {
		t.Fatal("refilled token denied")
	}
	if ok, _ := s.Allow("a"); ok {
		t.Fatal("more than one token refilled")
	}
}

func TestMemoryStoreKeysIndependent(t *testing.T) {
	s, _ := newTestStore(testPolicy)
	for range 3 {
		s.Allow("a")
	}

	if ok, _ := s.Allow("b"); !ok {
		t.Fatal("key b denied after key a ran out")
	}
}

func TestMemoryStoreDeniedDoesNotConsume(t *testing.T) {
	s, clock := newTestStore(testPolicy)
	for range 3 {
		s.Allow("a")
	}
	for range 5 {
		if ok, _ := s.Allow("a"); ok {
			t.Fatal("request allowed with empty bucket")
		}
	}

	clock.advance(time.Second)

	if ok, _ := s.Allow("a"); !ok {
		t.Fatal("denied requests pushed back the retry time")
	}
}

func TestMemoryStoreCleanup(t *testing.T) {
	s, clock := newTestStore(testPolicy)
	s.Allow("full")
	clock.advance(time.Second)
	s.Allow("used")

	s.Cleanup()

	if len(s.limiters) != 1 {
		t.Fatalf("len(limiters) = %d, want 1", len(s.limiters))
	}
	if _, ok := s.limiters["used"]; !ok {
		t.Fatal("key with spent tokens was removed")
	}
}

func TestMemoryStoreConcurrent(t *testing.T) {
	s, _ := newTestStore(Policy{Name: "test", Limit: 100, Window: time.Hour})

	var allowed atomic.Int64
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 4 {
				if ok, _ := s.Allow("a"); ok {
					allowed.Add(1)
				}
			}
		})
	}
	wg.Wait()

	if got := allowed.Load(); got != 100 {
		t.Fatalf("allowed = %d, want 100", got)
	}
}

func TestPolicies(t *testing.T) {
	tests := []struct {
		policy Policy
		limit  int
		window time.Duration
	}{
		{PolicyIPFuse, 600, time.Minute},
		{PolicyLoginIP, 10, time.Minute},
		{PolicyLoginEmail, 5, time.Minute},
		{PolicySignupIP, 5, time.Hour},
		{PolicyUser, 120, time.Minute},
		{PolicyLinkWrite, 30, time.Minute},
	}
	for _, tt := range tests {
		if tt.policy.Limit != tt.limit || tt.policy.Window != tt.window {
			t.Errorf("%s = %d/%v, want %d/%v",
				tt.policy.Name, tt.policy.Limit, tt.policy.Window, tt.limit, tt.window)
		}
	}
}
