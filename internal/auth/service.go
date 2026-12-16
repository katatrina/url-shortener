package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/katatrina/url-shortener/internal/session"
	"github.com/katatrina/url-shortener/internal/user"
	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

type Service struct {
	userSvc     *user.Service
	sessionSvc  *session.Service
	otpCodeRepo *OTPCodeRepository
	mailer      Mailer
}

func NewService(
	userSvc *user.Service,
	sessionSvc *session.Service,
	otpCodeRepo *OTPCodeRepository,
	mailer Mailer,
) *Service {
	return &Service{
		userSvc:     userSvc,
		sessionSvc:  sessionSvc,
		otpCodeRepo: otpCodeRepo,
		mailer:      mailer,
	}
}

type AuthResult struct {
	User             *user.User
	SessionToken     string
	SessionExpiresAt time.Time
}

func newAuthResult(u *user.User, token string, sess *session.Session) *AuthResult {
	return &AuthResult{
		User:             u,
		SessionToken:     token,
		SessionExpiresAt: sess.ExpiresAt,
	}
}

type LoginParams struct {
	Email    string
	Password string
}

func (s *Service) Login(ctx context.Context, arg LoginParams) (*AuthResult, error) {
	u, err := s.userSvc.GetUserByEmail(ctx, arg.Email)
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return nil, ErrCredentialsIncorrect
		}
		return nil, err
	}

	// Signed up with Google and never set a password.
	if u.PasswordHash == nil {
		return nil, ErrCredentialsIncorrect
	}

	if err = bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(arg.Password)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return nil, ErrCredentialsIncorrect
		}
		return nil, fmt.Errorf("compare password: %w", err)
	}

	token, sess, err := s.sessionSvc.Create(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	return newAuthResult(u, token, sess), nil
}

func (s *Service) Logout(ctx context.Context, sessionToken string) error {
	return s.sessionSvc.Delete(ctx, sessionToken)
}
