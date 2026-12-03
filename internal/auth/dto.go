package auth

import (
	"strings"
)

type SignupRequest struct {
	Email    string `json:"email"    validate:"required,max=254,ascii_email"`
	Password string `json:"password" validate:"required,min=8,max=32,max_bytes=72"`
}

func (r *SignupRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
}

type LoginRequest struct {
	Email    string `json:"email"    validate:"required"`
	Password string `json:"password" validate:"required"`
}

func (r *LoginRequest) Normalize() {
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
}
