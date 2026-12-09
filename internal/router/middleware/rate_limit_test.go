package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/session"
)

// fakeLimiter allows the first n calls and records every key it sees.
type fakeLimiter struct {
	n    int
	keys []string
}

func (f *fakeLimiter) Allow(key string) (bool, time.Duration) {
	f.keys = append(f.keys, key)
	if len(f.keys) <= f.n {
		return true, 0
	}
	return false, 3 * time.Second
}

func newRateLimitRouter(l *fakeLimiter, key KeyFunc, before ...gin.HandlerFunc) (*gin.Engine, *bool) {
	ran := false
	r := gin.New()
	handlers := append(before, RateLimit(l, key), func(c *gin.Context) {
		ran = true
		c.Status(http.StatusOK)
	})
	r.GET("/x", handlers...)
	return r, &ran
}

func TestRateLimitBlocksWith429(t *testing.T) {
	l := &fakeLimiter{n: 2}
	r, ran := newRateLimitRouter(l, ByIP)

	for i := range 2 {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i+1, w.Code)
		}
	}

	*ran = false
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got != "3" {
		t.Fatalf("Retry-After = %q, want 3", got)
	}
	if !strings.Contains(w.Body.String(), `"RATE_LIMITED"`) {
		t.Fatalf("body = %s, want code RATE_LIMITED", w.Body.String())
	}
	if *ran {
		t.Fatal("handler ran after 429")
	}
}

func TestByIPKey(t *testing.T) {
	l := &fakeLimiter{n: 1}
	r, _ := newRateLimitRouter(l, ByIP)

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "203.0.113.7:1234"
	r.ServeHTTP(httptest.NewRecorder(), req)

	if len(l.keys) != 1 || l.keys[0] != "203.0.113.7" {
		t.Fatalf("keys = %v, want [203.0.113.7]", l.keys)
	}
}

func TestByUserKey(t *testing.T) {
	l := &fakeLimiter{n: 1}
	fakeAuth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(session.WithUserID(c.Request.Context(), "user-1"))
	}
	r, _ := newRateLimitRouter(l, ByUser, fakeAuth)

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))

	if len(l.keys) != 1 || l.keys[0] != "user-1" {
		t.Fatalf("keys = %v, want [user-1]", l.keys)
	}
}
