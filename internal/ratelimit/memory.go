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

// Counter counts events per key and tells when a key has used up its allowance.
type Counter interface {
	Allow(key string) (ok bool, retryAfter time.Duration)
	Exhausted(key string) bool
	Reset(key string)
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

// Exhausted reports whether key has no token left, without taking one.
func (s *MemoryStore) Exhausted(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.limiters[key]
	if !ok {
		return false
	}
	return l.TokensAt(s.now()) < 1
}

// Reset forgets key, so it starts again with a full bucket.
func (s *MemoryStore) Reset(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.limiters, key)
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
	RequestPerIP     *MemoryStore
	RequestPerUser   *MemoryStore
	LinkWritePerUser *MemoryStore

	LoginPerIP           *MemoryStore
	LoginPerEmail        *MemoryStore
	LoginFailurePerIP    *MemoryStore
	LoginFailurePerEmail *MemoryStore
	GoogleLoginPerIP     *MemoryStore

	SendSignupCodePerIP      *MemoryStore
	SignupPerIP              *MemoryStore
	SignupMailPerEmailMinute *MemoryStore
	SignupMailPerEmailDay    *MemoryStore
	SignupMailPerIPDay       *MemoryStore
}

func NewSet() *Set {
	return &Set{
		RequestPerIP:     NewMemoryStore(PolicyRequestPerIP),
		RequestPerUser:   NewMemoryStore(PolicyRequestPerUser),
		LinkWritePerUser: NewMemoryStore(PolicyLinkWritePerUser),

		LoginPerIP:           NewMemoryStore(PolicyLoginPerIP),
		LoginPerEmail:        NewMemoryStore(PolicyLoginPerEmail),
		LoginFailurePerIP:    NewMemoryStore(PolicyLoginFailurePerIP),
		LoginFailurePerEmail: NewMemoryStore(PolicyLoginFailurePerEmail),
		GoogleLoginPerIP:     NewMemoryStore(PolicyGoogleLoginPerIP),

		SendSignupCodePerIP:      NewMemoryStore(PolicySendSignupCodePerIP),
		SignupPerIP:              NewMemoryStore(PolicySignupPerIP),
		SignupMailPerEmailMinute: NewMemoryStore(PolicySignupMailPerEmailMinute),
		SignupMailPerEmailDay:    NewMemoryStore(PolicySignupMailPerEmailDay),
		SignupMailPerIPDay:       NewMemoryStore(PolicySignupMailPerIPDay),
	}
}

// RunCleanup cleans every store each interval until ctx is cancelled.
func (s *Set) RunCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	stores := []*MemoryStore{
		s.RequestPerIP, s.RequestPerUser, s.LinkWritePerUser,
		s.LoginPerIP, s.LoginPerEmail, s.LoginFailurePerIP, s.LoginFailurePerEmail, s.GoogleLoginPerIP,
		s.SendSignupCodePerIP, s.SignupPerIP,
		s.SignupMailPerEmailMinute, s.SignupMailPerEmailDay, s.SignupMailPerIPDay,
	}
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
