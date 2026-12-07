package middleware

import (
	"log/slog"
	"runtime/debug"

	"github.com/gin-gonic/gin"
)

// Recovery logs a panic and lets onPanic write the response, since each engine answers in its own format.
func Recovery(onPanic gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			r := recover()
			if r == nil {
				return
			}

			slog.ErrorContext(c.Request.Context(), "panic recovered",
				slog.String("method", c.Request.Method),
				slog.String("path", c.Request.URL.Path),
				slog.Any("panic", r),
				slog.String("stack", string(debug.Stack())),
			)

			onPanic(c)
		}()

		c.Next()
	}
}
