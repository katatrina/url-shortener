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

// CaptchaVerifier checks a captcha token. An error means no trustworthy answer
// (provider down or misconfigured).
type CaptchaVerifier interface {
	Verify(ctx context.Context, token, action, remoteIP string) (valid bool, err error)
}

// requireCaptcha turns a verification result into an API error. Without a
// trustworthy answer it blocks the request: letting bots through is worse.
func requireCaptcha(ctx context.Context, verifier CaptchaVerifier, token, action, remoteIP string) *apperror.AppError {
	if token == "" {
		return apperror.New(http.StatusBadRequest, apperror.CodeCaptchaRequired, "Captcha verification is required")
	}

	valid, err := verifier.Verify(ctx, token, action, remoteIP)
	if err != nil {
		slog.ErrorContext(ctx, "captcha verification unavailable, blocking request",
			slog.String("action", action),
			slog.Any("error", err),
		)
		return apperror.New(http.StatusServiceUnavailable, apperror.CodeCaptchaUnavailable,
			"Captcha verification is unavailable, please try again later")
	}
	if !valid {
		return apperror.New(http.StatusBadRequest, apperror.CodeCaptchaInvalid, "Captcha verification failed")
	}
	return nil
}
