package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/session"
)

// Error codes the login page gets in its URL.
const (
	googleLoginFailed      = "google_failed"
	googleLoginEmailTaken  = "google_email_taken"
	googleLoginRateLimited = "google_rate_limited"
)

// GoogleLogin sends the browser to Google. It is opened as a page, not fetched.
func (h *Handler) GoogleLogin(c *gin.Context) error {
	attempt := newGoogleLoginAttempt(c.Query("redirect"))
	setGoogleLoginCookie(c.Writer, attempt)

	c.Redirect(http.StatusFound, h.googleClient.AuthURL(attempt.State, attempt.Nonce, attempt.PKCEVerifier))
	return nil
}

// GoogleCallback is where Google sends the browser back. It always ends on the
// frontend, since the user would see an API error as raw JSON.
func (h *Handler) GoogleCallback(c *gin.Context) error {
	ctx := c.Request.Context()

	attempt, ok := googleLoginAttemptFromRequest(c.Request)
	clearGoogleLoginCookie(c.Writer)
	// A different state means this browser didn't start the login.
	if !ok || c.Query("state") != attempt.State {
		h.redirectToLogin(c, attempt.Redirect, googleLoginFailed)
		return nil
	}

	if googleErr := c.Query("error"); googleErr != "" {
		if googleErr == "access_denied" { // The user pressed cancel.
			h.redirectToLogin(c, attempt.Redirect, "")
			return nil
		}
		slog.ErrorContext(ctx, "googleauth login refused", slog.String("error", googleErr))
		h.redirectToLogin(c, attempt.Redirect, googleLoginFailed)
		return nil
	}

	if ok, _ := h.googleLoginPerIPLimiter.Allow(c.ClientIP()); !ok {
		h.redirectToLogin(c, attempt.Redirect, googleLoginRateLimited)
		return nil
	}

	identity, err := h.googleClient.Exchange(ctx, c.Query("code"), attempt.Nonce, attempt.PKCEVerifier)
	if err != nil {
		slog.ErrorContext(ctx, "googleauth code exchange failed", slog.Any("error", err))
		h.redirectToLogin(c, attempt.Redirect, googleLoginFailed)
		return nil
	}

	result, err := h.authSvc.LoginWithGoogle(ctx, identity)
	if errors.Is(err, ErrGoogleEmailTaken) {
		h.redirectToLogin(c, attempt.Redirect, googleLoginEmailTaken)
		return nil
	}
	if err != nil {
		slog.ErrorContext(ctx, "googleauth login failed", slog.Any("error", err))
		h.redirectToLogin(c, attempt.Redirect, googleLoginFailed)
		return nil
	}

	session.SetCookie(c.Writer, result.SessionToken, result.SessionExpiresAt)

	// The login page sends signed-in users on to redirect, after checking it.
	h.redirectToLogin(c, attempt.Redirect, "")
	return nil
}

func (h *Handler) redirectToLogin(c *gin.Context, redirect, errorCode string) {
	query := url.Values{}
	if redirect != "" {
		query.Set("redirect", redirect)
	}
	if errorCode != "" {
		query.Set("error", errorCode)
	}

	target := h.frontendURL + "/login"
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	c.Redirect(http.StatusFound, target)
}
