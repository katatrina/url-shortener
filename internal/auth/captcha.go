package auth

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/katatrina/url-shortener/internal/apperror"
)

const (
	signupCaptchaAction = "signup"
	loginCaptchaAction  = "login"
)

// CaptchaVerifier checks a captcha token. An error means the provider is unavailable.
type CaptchaVerifier interface {
	Verify(ctx context.Context, token, action, remoteIP string) (valid bool, err error)
}

// requireCaptcha turns a verification result into an API error. When the provider
// is unavailable it lets the request through and leaves rate limits as the guard.
func requireCaptcha(ctx context.Context, verifier CaptchaVerifier, token, action, remoteIP string) *apperror.AppError {
	if token == "" {
		return apperror.New(http.StatusBadRequest, apperror.CodeCaptchaRequired, "Captcha verification is required")
	}

	valid, err := verifier.Verify(ctx, token, action, remoteIP)
	if err != nil {
		slog.WarnContext(ctx, "captcha provider unavailable, letting request through",
			slog.String("action", action),
			slog.Any("error", err),
		)
		return nil
	}
	if !valid {
		return apperror.New(http.StatusBadRequest, apperror.CodeCaptchaInvalid, "Captcha verification failed")
	}
	return nil
}
