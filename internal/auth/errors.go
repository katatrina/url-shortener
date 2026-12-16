package auth

import "errors"

var (
	ErrCredentialsIncorrect = errors.New("incorrect email or password")
	ErrMailNotSent          = errors.New("mail not sent")

	ErrGoogleEmailUnverified = errors.New("googleauth account email is not verified")
	// The email has an account that this Google account may not open.
	ErrGoogleEmailTaken = errors.New("email already belongs to another account")

	ErrOTPCodeInvalid   = errors.New("otp code is invalid")
	ErrOTPCodeExpired   = errors.New("otp code has expired")
	ErrOTPCodeExhausted = errors.New("otp code has no attempts left")

	// The ticket doesn't exist, or belongs to another recipient or purpose.
	ErrOTPCodeNotFound = errors.New("otp code not found")

	// Each flow turns the OTP code errors into its own.
	ErrSignupVerificationCodeInvalid   = errors.New("signup verification code is invalid")
	ErrSignupVerificationCodeExpired   = errors.New("signup verification code has expired")
	ErrSignupVerificationCodeExhausted = errors.New("signup verification code has no attempts left")
	ErrSignupTicketInvalid             = errors.New("signup ticket is invalid")
)
