package middleware

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/session"
)

func Auth(sessionSvc *session.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()

		token, ok := session.TokenFromRequest(c.Request)
		if !ok {
			response.Fail(c, apperror.New(http.StatusUnauthorized, apperror.CodeUnauthorized,
				"Authentication required"))
			c.Abort()
			return
		}

		userID, err := sessionSvc.Verify(ctx, token)
		if err != nil {
			if errors.Is(err, session.ErrSessionNotFound) {
				response.Fail(c, apperror.New(http.StatusUnauthorized, apperror.CodeUnauthorized,
					"Invalid or expired session"))
			} else {
				slog.ErrorContext(ctx, "verify session failed", slog.Any("error", err))
				response.Internal(c)
			}
			c.Abort()
			return
		}

		c.Request = c.Request.WithContext(session.WithUserID(ctx, userID))
		c.Next()
	}
}
