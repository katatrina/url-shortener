package auth

import (
	"context"

	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/ratelimit"
	"github.com/katatrina/url-shortener/internal/turnstile"
)

const loginCaptchaAction = "login"

// LoginGuard asks for a captcha once an IP or an email has too many failed logins.
type LoginGuard struct {
	failIPCounter    ratelimit.Counter
	failEmailCounter ratelimit.Counter
	captchaVerifier  turnstile.Verifier
}

func NewLoginGuard(failIPCounter, failEmailCounter ratelimit.Counter, captchaVerifier turnstile.Verifier) *LoginGuard {
	return &LoginGuard{
		failIPCounter:    failIPCounter,
		failEmailCounter: failEmailCounter,
		captchaVerifier:  captchaVerifier,
	}
}

// Check verifies the captcha token only when one is required. It never counts a failure.
func (g *LoginGuard) Check(ctx context.Context, ip, email, token string) *apperror.AppError {
	if !g.captchaRequired(ip, email) {
		return nil
	}
	return turnstile.Check(ctx, g.captchaVerifier, token, loginCaptchaAction, ip)
}

// RecordFailure counts a wrong password and reports whether the next attempt needs a captcha.
func (g *LoginGuard) RecordFailure(ip, email string) (captchaRequired bool) {
	g.failIPCounter.Allow(ip)
	g.failEmailCounter.Allow(email)
	return g.captchaRequired(ip, email)
}

// RecordSuccess clears the email counter. The IP counter stays, so a login to
// one's own account can't wipe the failures spent on others.
func (g *LoginGuard) RecordSuccess(email string) {
	g.failEmailCounter.Reset(email)
}

func (g *LoginGuard) captchaRequired(ip, email string) bool {
	return g.failIPCounter.Exhausted(ip) || g.failEmailCounter.Exhausted(email)
}
