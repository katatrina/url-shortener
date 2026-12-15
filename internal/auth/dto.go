package auth

import "strings"

// SendSignupCodeRequest checks the same fields as SignupRequest, so a bad password
// is caught before a code is sent.
type SendSignupCodeRequest struct {
	Email        string `json:"email"    validate:"required,max=254,ascii_email"`
	Password     string `json:"password" validate:"required,min=8,max=32,max_bytes=72"`
	CaptchaToken string `json:"captchaToken"`
}

func (r *SendSignupCodeRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
	r.CaptchaToken = strings.TrimSpace(r.CaptchaToken)
}

type SignupCodeResponse struct {
	Ticket string `json:"ticket"`
}

// ResendSignupCodeRequest isn't validated: the user types none of it, and
// anything wrong just doesn't match a ticket.
type ResendSignupCodeRequest struct {
	Email  string `json:"email"`
	Ticket string `json:"ticket"`
}

func (r *ResendSignupCodeRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
	r.Ticket = strings.TrimSpace(r.Ticket)
}

type SignupRequest struct {
	Email            string `json:"email"    validate:"required,max=254,ascii_email"`
	Password         string `json:"password" validate:"required,min=8,max=32,max_bytes=72"`
	VerificationCode string `json:"verificationCode"`
	Ticket           string `json:"ticket"`
}

func (r *SignupRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
	r.VerificationCode = strings.TrimSpace(r.VerificationCode)
	r.Ticket = strings.TrimSpace(r.Ticket)
}

type LoginRequest struct {
	Email        string `json:"email"    validate:"required"`
	Password     string `json:"password" validate:"required"`
	CaptchaToken string `json:"captchaToken"`
}

func (r *LoginRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
	r.CaptchaToken = strings.TrimSpace(r.CaptchaToken)
}
