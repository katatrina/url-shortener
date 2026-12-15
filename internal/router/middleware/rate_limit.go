package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/ratelimit"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/session"
)

// KeyFunc picks the key a request is counted under.
type KeyFunc func(c *gin.Context) string

func ByIP(c *gin.Context) string {
	return c.ClientIP()
}

// ByUserID must run after Auth.
func ByUserID(c *gin.Context) string {
	return session.UserID(c.Request.Context())
}

func RateLimit(l ratelimit.Limiter, key KeyFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, wait := l.Allow(key(c)); !ok {
			response.Fail(c, apperror.RateLimited(wait))
			c.Abort()
			return
		}
		c.Next()
	}
}
