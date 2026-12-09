package ratelimit

import (
	"context"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limiter reports whether a request for key may proceed and, if not, how long to wait.
type Limiter interface {
	Allow(key string) (ok bool, retryAfter time.Duration)
}

// MemoryStore keeps one token bucket per key in process memory.
// Each machine counts on its own, and counts reset on restart.
type MemoryStore struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	policy   Policy
	now      func() time.Time
}

func NewMemoryStore(p Policy) *MemoryStore {
	return &MemoryStore{
		limiters: make(map[string]*rate.Limiter),
		policy:   p,
		now:      time.Now,
	}
}

func (s *MemoryStore) Allow(key string) (bool, time.Duration) {
	// Held for the whole call so Cleanup can't drop a bucket in use
	// and a cancelled reservation always gives its token back.
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.limiters[key]
	if !ok {
		l = rate.NewLimiter(rate.Every(s.policy.Window/time.Duration(s.policy.Limit)), s.policy.Limit)
		s.limiters[key] = l
	}

	now := s.now()
	r := l.ReserveN(now, 1)
	if d := r.DelayFrom(now); d > 0 {
		// A denied request must not push back the next allowed one.
		r.CancelAt(now)
		return false, d
	}

	return true, 0
}

// Cleanup drops keys whose bucket has refilled; they behave like new keys.
func (s *MemoryStore) Cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for key, l := range s.limiters {
		if l.TokensAt(now) >= float64(s.policy.Limit) {
			delete(s.limiters, key)
		}
	}
}

// Set holds one store per policy.
type Set struct {
	IPFuse     *MemoryStore
	LoginIP    *MemoryStore
	LoginEmail *MemoryStore
	SignupIP   *MemoryStore
	User       *MemoryStore
	LinkWrite  *MemoryStore
}

func NewSet() *Set {
	return &Set{
		IPFuse:     NewMemoryStore(PolicyIPFuse),
		LoginIP:    NewMemoryStore(PolicyLoginIP),
		LoginEmail: NewMemoryStore(PolicyLoginEmail),
		SignupIP:   NewMemoryStore(PolicySignupIP),
		User:       NewMemoryStore(PolicyUser),
		LinkWrite:  NewMemoryStore(PolicyLinkWrite),
	}
}

// RunCleanup cleans every store each interval until ctx is cancelled.
func (s *Set) RunCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	stores := []*MemoryStore{s.IPFuse, s.LoginIP, s.LoginEmail, s.SignupIP, s.User, s.LinkWrite}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, st := range stores {
				st.Cleanup()
			}
		}
	}
}
