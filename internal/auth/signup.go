package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/katatrina/url-shortener/internal/user"
	"golang.org/x/crypto/bcrypt"
)

// EnsureEmailAvailable returns user.ErrEmailExists if email already has an account.
func (s *Service) EnsureEmailAvailable(ctx context.Context, email string) error {
	_, err := s.userSvc.GetUserByEmail(ctx, email)
	if err == nil {
		return user.ErrEmailExists
	}
	if !errors.Is(err, user.ErrUserNotFound) {
		return err
	}

	return nil
}

// CheckSignupTicket returns ErrSignupTicketInvalid unless ticket was issued for
// this email. A ticket whose code expired still counts.
func (s *Service) CheckSignupTicket(ctx context.Context, email, ticket string) error {
	_, err := s.otpCodeRepo.Find(ctx, ticket, strings.ToLower(email), OTPCodePurposeSignup)
	if errors.Is(err, ErrOTPCodeNotFound) {
		return ErrSignupTicketInvalid
	}
	if err != nil {
		return fmt.Errorf("find signup ticket: %w", err)
	}

	return nil
}

// SendSignupCode mails a signup code and returns the ticket the signup step must carry.
func (s *Service) SendSignupCode(ctx context.Context, email string) (ticket string, err error) {
	ticket, code, err := s.IssueOTPCode(ctx, email, OTPCodePurposeSignup)
	if err != nil {
		return "", err
	}

	if err := s.mailSignupCode(ctx, email, code); err != nil {
		return "", err
	}

	return ticket, nil
}

// ResendSignupCode mails a fresh code for ticket; the old code stops working.
func (s *Service) ResendSignupCode(ctx context.Context, email, ticket string) error {
	code, err := s.ReissueOTPCode(ctx, ticket, email, OTPCodePurposeSignup)
	if errors.Is(err, ErrOTPCodeNotFound) {
		return ErrSignupTicketInvalid
	}
	if err != nil {
		return err
	}

	return s.mailSignupCode(ctx, email, code)
}

func (s *Service) mailSignupCode(ctx context.Context, email, code string) error {
	msg, err := NewSendSignupCodeMessage(email, code)
	if err != nil {
		return err
	}

	if err := s.mailer.Send(ctx, msg); err != nil {
		return fmt.Errorf("%w: %w", ErrMailNotSent, err)
	}

	return nil
}

type SignupParams struct {
	Email            string
	Password         string
	VerificationCode string
	Ticket           string
}

// Signup creates the account once the code on the ticket proves the user owns
// the email. The code is deleted only after the account exists, so if a step
// before that fails the user can enter it again.
func (s *Service) Signup(ctx context.Context, arg SignupParams) (*AuthResult, error) {
	err := s.VerifyOTPCode(ctx, arg.Ticket, arg.Email, OTPCodePurposeSignup, arg.VerificationCode)
	switch {
	case errors.Is(err, ErrOTPCodeInvalid):
		return nil, ErrSignupVerificationCodeInvalid
	case errors.Is(err, ErrOTPCodeExpired):
		return nil, ErrSignupVerificationCodeExpired
	case errors.Is(err, ErrOTPCodeExhausted):
		return nil, ErrSignupVerificationCodeExhausted
	case errors.Is(err, ErrOTPCodeNotFound):
		// Most likely another tab or device already finished signing up.
		return nil, s.signupTicketNotFound(ctx, arg.Email)
	case err != nil:
		return nil, err
	}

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

	// Includes other tabs' tickets. A leftover code can't create a second
	// account: the unique email index stops it.
	if err := s.DeleteOTPCodes(ctx, arg.Email, OTPCodePurposeSignup); err != nil {
		slog.ErrorContext(ctx, "delete signup codes failed", slog.Any("error", err))
	}

	return newAuthResult(u, token, sess), nil
}

// signupTicketNotFound tells "already signed up elsewhere" apart from a bad ticket.
func (s *Service) signupTicketNotFound(ctx context.Context, email string) error {
	if err := s.EnsureEmailAvailable(ctx, email); err != nil {
		return err
	}
	return ErrSignupVerificationCodeInvalid
}
