package auth

import (
	"strings"
)

type SignupRequest struct {
	Email    string `json:"email"    validate:"required,max=254,ascii_email"`
	Password string `json:"password" validate:"required,min=8,max=32,max_bytes=72"`
	// Checked by the handler, so a missing token reads as CAPTCHA_REQUIRED.
	TurnstileToken string `json:"turnstileToken"`
}

func (r *SignupRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
	r.TurnstileToken = strings.TrimSpace(r.TurnstileToken)
}

type LoginRequest struct {
	Email          string `json:"email"    validate:"required"`
	Password       string `json:"password" validate:"required"`
	TurnstileToken string `json:"turnstileToken"`
}

func (r *LoginRequest) Normalize() {
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.TurnstileToken = strings.TrimSpace(r.TurnstileToken)
}
