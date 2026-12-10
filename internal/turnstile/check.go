package turnstile

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/katatrina/url-shortener/internal/apperror"
)

// Check turns a verification result into an API error. When Cloudflare is
// unavailable it lets the request through and leaves rate limits as the guard.
func Check(ctx context.Context, verifier Verifier, token, action, remoteIP string) *apperror.AppError {
	if token == "" {
		return apperror.New(http.StatusBadRequest, apperror.CodeCaptchaRequired, "Captcha verification is required")
	}

	err := verifier.Verify(ctx, token, action, remoteIP)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrInvalid):
		return apperror.New(http.StatusBadRequest, apperror.CodeCaptchaInvalid, "Captcha verification failed")
	default:
		slog.WarnContext(ctx, "turnstile unavailable, letting request through",
			slog.String("action", action),
			slog.Any("error", err),
		)
		return nil
	}
}
