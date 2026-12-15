package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// OTPCodePurpose tells apart codes for the same recipient.
type OTPCodePurpose string

const OTPCodePurposeSignup OTPCodePurpose = "signup"

// TTL is how long a code of this purpose stays valid.
func (p OTPCodePurpose) TTL() time.Duration {
	switch p {
	case OTPCodePurposeSignup:
		return 10 * time.Minute
	}
	panic("unknown OTP code purpose: " + string(p))
}

// MaxAttempts is how many wrong guesses a code of this purpose allows.
func (p OTPCodePurpose) MaxAttempts() int {
	switch p {
	case OTPCodePurposeSignup:
		return 5
	}
	panic("unknown OTP code purpose: " + string(p))
}

// OTPCode is one issued code, keyed by the ticket handed to whoever asked for it.
type OTPCode struct {
	Ticket    string
	Recipient string
	Purpose   OTPCodePurpose
	Code      string
	Attempts  int
	ExpiresAt time.Time
}

// NewOTPCode returns a random 6-digit code.
func NewOTPCode() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000)) // never fails since Go 1.24
	return fmt.Sprintf("%06d", n.Int64())
}

// NewOTPTicket returns a random, unguessable ticket.
func NewOTPTicket() string {
	return rand.Text()
}

// IssueOTPCode starts a new ticket for recipient and returns it with its code.
func (s *Service) IssueOTPCode(
	ctx context.Context,
	recipient string,
	purpose OTPCodePurpose,
) (ticket, code string, err error) {
	ticket, code = NewOTPTicket(), NewOTPCode()

	if err := s.otpCodeRepo.Insert(ctx, InsertOTPCodeCommand{
		Ticket:    ticket,
		Recipient: strings.ToLower(recipient),
		Purpose:   purpose,
		Code:      code,
		ExpiresAt: time.Now().Add(purpose.TTL()),
	}); err != nil {
		return "", "", fmt.Errorf("insert OTP code: %w", err)
	}

	return ticket, code, nil
}

// ReissueOTPCode replaces the code on ticket, even an expired or exhausted one.
// It returns ErrOTPCodeNotFound if the ticket isn't this recipient's.
func (s *Service) ReissueOTPCode(
	ctx context.Context,
	ticket string,
	recipient string,
	purpose OTPCodePurpose,
) (code string, err error) {
	code = NewOTPCode()

	replaced, err := s.otpCodeRepo.Replace(ctx, InsertOTPCodeCommand{
		Ticket:    ticket,
		Recipient: strings.ToLower(recipient),
		Purpose:   purpose,
		Code:      code,
		ExpiresAt: time.Now().Add(purpose.TTL()),
	})
	if err != nil {
		return "", fmt.Errorf("replace OTP code: %w", err)
	}
	if !replaced {
		return "", ErrOTPCodeNotFound
	}

	return code, nil
}

// VerifyOTPCode counts an attempt and checks code. It returns ErrOTPCodeInvalid,
// ErrOTPCodeExpired, ErrOTPCodeExhausted or ErrOTPCodeNotFound if it can't be used.
// A correct code isn't used up: the caller deletes it once its own step is done.
func (s *Service) VerifyOTPCode(
	ctx context.Context,
	ticket string,
	recipient string,
	purpose OTPCodePurpose,
	code string,
) error {
	recipient = strings.ToLower(recipient)
	maxAttempts := purpose.MaxAttempts()
	now := time.Now() // The same clock that set ExpiresAt, not the database's.

	// Count the attempt before comparing, so parallel guesses can't skip the limit.
	stored, counted, err := s.otpCodeRepo.IncrementAttempts(ctx, ticket, recipient, purpose, maxAttempts, now)
	if err != nil {
		return fmt.Errorf("count OTP code attempt: %w", err)
	}
	if !counted {
		// Only used to tell the user why; the ticket can't be used either way.
		c, err := s.otpCodeRepo.Find(ctx, ticket, recipient, purpose)
		if err != nil {
			return err
		}
		return otpCodeFailure(c, now, maxAttempts)
	}

	return checkOTPCode(stored, code, maxAttempts)
}

// DeleteOTPCodes drops every code of this purpose for recipient.
func (s *Service) DeleteOTPCodes(ctx context.Context, recipient string, purpose OTPCodePurpose) error {
	return s.otpCodeRepo.DeleteByRecipient(ctx, strings.ToLower(recipient), purpose)
}

// checkOTPCode compares a submitted code with the stored row, after the
// attempt was counted. A miss on the last attempt says so right away.
func checkOTPCode(stored OTPCode, submitted string, maxAttempts int) error {
	if stored.Code == submitted {
		return nil
	}
	if stored.Attempts >= maxAttempts {
		return ErrOTPCodeExhausted
	}
	return ErrOTPCodeInvalid
}

// otpCodeFailure says why an attempt on c could not be counted.
func otpCodeFailure(c OTPCode, now time.Time, maxAttempts int) error {
	if !c.ExpiresAt.After(now) {
		return ErrOTPCodeExpired
	}
	if c.Attempts >= maxAttempts {
		return ErrOTPCodeExhausted
	}
	return ErrOTPCodeInvalid
}
