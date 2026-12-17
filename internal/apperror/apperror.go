package apperror

import (
	"net/http"
	"time"
)

type ErrorCode string

const (
	CodeJSONFormatInvalid               ErrorCode = "INVALID_JSON_FORMAT"
	CodeValidationFailed                ErrorCode = "VALIDATION_FAILED"
	CodeEmailAlreadyExists              ErrorCode = "EMAIL_ALREADY_EXISTS"
	CodeInternalServerError             ErrorCode = "INTERNAL_SERVER_ERROR"
	CodeCredentialsIncorrect            ErrorCode = "INCORRECT_CREDENTIALS"
	CodeUnauthorized                    ErrorCode = "UNAUTHORIZED"
	CodePayloadTooLarge                 ErrorCode = "PAYLOAD_TOO_LARGE"
	CodeSlugAlreadyExists               ErrorCode = "SLUG_ALREADY_EXISTS"
	CodeLinkQuotaExceeded               ErrorCode = "LINK_QUOTA_EXCEEDED"
	CodeLinkNotFound                    ErrorCode = "LINK_NOT_FOUND"
	CodeDestinationURLNotAllowed        ErrorCode = "DESTINATION_URL_NOT_ALLOWED"
	CodeDestinationURLUnsafe            ErrorCode = "DESTINATION_URL_UNSAFE"
	CodeDestinationCheckUnavailable     ErrorCode = "DESTINATION_CHECK_UNAVAILABLE"
	CodeUserNotFound                    ErrorCode = "USER_NOT_FOUND"
	CodeRateLimited                     ErrorCode = "RATE_LIMITED"
	CodeRouteNotFound                   ErrorCode = "ROUTE_NOT_FOUND"
	CodeCaptchaRequired                 ErrorCode = "CAPTCHA_REQUIRED"
	CodeCaptchaInvalid                  ErrorCode = "CAPTCHA_INVALID"
	CodeCaptchaUnavailable              ErrorCode = "CAPTCHA_UNAVAILABLE"
	CodeSignupVerificationCodeInvalid   ErrorCode = "SIGNUP_VERIFICATION_CODE_INVALID"
	CodeSignupVerificationCodeExpired   ErrorCode = "SIGNUP_VERIFICATION_CODE_EXPIRED"
	CodeSignupVerificationCodeExhausted ErrorCode = "SIGNUP_VERIFICATION_CODE_EXHAUSTED"
	CodeSignupTicketInvalid             ErrorCode = "SIGNUP_TICKET_INVALID"
	CodeMailUnavailable                 ErrorCode = "MAIL_UNAVAILABLE"
)

type FieldErrorCode string

const (
	FieldCodeRequired      FieldErrorCode = "REQUIRED"
	FieldCodeFormatInvalid FieldErrorCode = "INVALID_FORMAT"
	FieldCodeTooShort      FieldErrorCode = "TOO_SHORT"
	FieldCodeTooLong       FieldErrorCode = "TOO_LONG"
	FieldCodeInvalid       FieldErrorCode = "INVALID"
	// FieldCodeWeakPassword FieldErrorCode = "WEAK_PASSWORD" // disabled: relaxed password policy
)

type FieldError struct {
	Field   string         `json:"field"`
	Code    FieldErrorCode `json:"code"`
	Message string         `json:"message"`
}

type AppError struct {
	HTTPStatus int
	Code       ErrorCode
	Message    string
	Fields     []FieldError
	RetryAfter time.Duration // RetryAfter sets the Retry-After header when non-zero.
}

func (e *AppError) Error() string {
	return string(e.Code) + ": " + e.Message
}

func New(httpStatus int, code ErrorCode, message string, fields ...FieldError) *AppError {
	return &AppError{
		HTTPStatus: httpStatus,
		Code:       code,
		Message:    message,
		Fields:     fields,
	}
}

func RateLimited(retryAfter time.Duration) *AppError {
	e := New(http.StatusTooManyRequests, CodeRateLimited, "Too many requests. Please try again later.")
	e.RetryAfter = retryAfter
	return e
}
