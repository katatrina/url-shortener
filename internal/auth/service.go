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
	userSvc    *user.Service
	sessionSvc *session.Service
}

func NewService(userSvc *user.Service, sessionSvc *session.Service) *Service {
	return &Service{
		userSvc:    userSvc,
		sessionSvc: sessionSvc,
	}
}

type SignupParams struct {
	Email    string
	Password string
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

func (s *Service) Signup(ctx context.Context, arg SignupParams) (*AuthResult, error) {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(arg.Password), bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u, err := s.userSvc.CreateUser(ctx, user.CreateUserParams{
		Email:        arg.Email,
		PasswordHash: string(passwordHash),
	})
	if err != nil {
		return nil, err
	}

	token, sess, err := s.sessionSvc.Create(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	return newAuthResult(u, token, sess), nil
}

type LoginParams struct {
	Email    string
	Password string
}

func (s *Service) Login(ctx context.Context, arg LoginParams) (*AuthResult, error) {
	u, err := s.userSvc.FindUserByEmail(ctx, arg.Email)
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return nil, ErrCredentialsIncorrect
		}
		return nil, err
	}

	if u.PasswordHash == nil {
		return nil, errors.New("user has no password hash")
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
