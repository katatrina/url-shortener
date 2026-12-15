package auth

import (
	"context"

	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/ratelimit"
)

// LoginGuard asks for a captcha once an IP or an email has too many failed logins.
type LoginGuard struct {
	failurePerIPCounter    ratelimit.Counter
	failurePerEmailCounter ratelimit.Counter
	captchaVerifier        CaptchaVerifier
}

func NewLoginGuard(failurePerIPCounter, failurePerEmailCounter ratelimit.Counter, captchaVerifier CaptchaVerifier) *LoginGuard {
	return &LoginGuard{
		failurePerIPCounter:    failurePerIPCounter,
		failurePerEmailCounter: failurePerEmailCounter,
		captchaVerifier:        captchaVerifier,
	}
}

// CheckCaptcha asks for a valid captcha token only once the IP or email has too
// many failed logins. It only reads the counters; RecordFailure records the failures.
func (g *LoginGuard) CheckCaptcha(ctx context.Context, ip, email, token string) *apperror.AppError {
	if !g.captchaRequired(ip, email) {
		return nil
	}
	return requireCaptcha(ctx, g.captchaVerifier, token, loginCaptchaAction, ip)
}

// RecordFailure counts a wrong password and reports whether the next attempt needs a captcha.
func (g *LoginGuard) RecordFailure(ip, email string) (captchaRequired bool) {
	g.failurePerIPCounter.Allow(ip)
	g.failurePerEmailCounter.Allow(email)
	return g.captchaRequired(ip, email)
}

// RecordSuccess clears the email counter. The IP counter stays, so a login to
// one's own account can't wipe the failures spent on others.
func (g *LoginGuard) RecordSuccess(email string) {
	g.failurePerEmailCounter.Reset(email)
}

func (g *LoginGuard) captchaRequired(ip, email string) bool {
	return g.failurePerIPCounter.Exhausted(ip) || g.failurePerEmailCounter.Exhausted(email)
}
