package router

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/auth"
	"github.com/katatrina/url-shortener/internal/link"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/user"
)

type handlerFunc func(c *gin.Context) error

func wrap(h handlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := h(c); err != nil {
			writeError(c, err)
		}
	}
}

func writeError(c *gin.Context, err error) {
	if appErr, ok := errors.AsType[*apperror.AppError](err); ok {
		response.Fail(c, appErr)
		return
	}

	switch {
	case errors.Is(err, user.ErrEmailExists):
		response.Fail(c, apperror.New(http.StatusConflict,
			apperror.CodeEmailAlreadyExists, "Email already exists"))
	case errors.Is(err, auth.ErrCredentialsIncorrect):
		response.Fail(c, apperror.New(http.StatusUnauthorized,
			apperror.CodeCredentialsIncorrect, "Incorrect email or password"))
	case errors.Is(err, auth.ErrSignupVerificationCodeInvalid):
		response.Fail(c, apperror.New(http.StatusBadRequest,
			apperror.CodeSignupVerificationCodeInvalid, "Verification code is invalid"))
	case errors.Is(err, auth.ErrSignupVerificationCodeExpired):
		response.Fail(c, apperror.New(http.StatusBadRequest,
			apperror.CodeSignupVerificationCodeExpired, "Verification code has expired"))
	case errors.Is(err, auth.ErrSignupVerificationCodeExhausted):
		response.Fail(c, apperror.New(http.StatusBadRequest,
			apperror.CodeSignupVerificationCodeExhausted, "Too many wrong attempts"))
	case errors.Is(err, auth.ErrSignupTicketInvalid):
		response.Fail(c, apperror.New(http.StatusBadRequest,
			apperror.CodeSignupTicketInvalid, "Signup ticket is invalid"))
	case errors.Is(err, auth.ErrMailNotSent):
		slog.ErrorContext(c.Request.Context(), "mail not sent",
			slog.Any("error", err),
		)
		response.Fail(c, apperror.New(http.StatusServiceUnavailable,
			apperror.CodeMailUnavailable, "Could not send the email, please try again"))
	case errors.Is(err, link.ErrSlugExists):
		response.Fail(c, apperror.New(http.StatusConflict,
			apperror.CodeSlugAlreadyExists, "Slug already exists"))
	case errors.Is(err, link.ErrLinkQuotaExceeded):
		response.Fail(c, apperror.New(http.StatusForbidden,
			apperror.CodeLinkQuotaExceeded, "You have reached your link limit"))
	case errors.Is(err, link.ErrDestinationURLNotAllowed):
		response.Fail(c, apperror.New(http.StatusUnprocessableEntity,
			apperror.CodeDestinationURLNotAllowed, "Links to this domain are not allowed"))
	case errors.Is(err, link.ErrDestinationURLUnsafe):
		response.Fail(c, apperror.New(http.StatusUnprocessableEntity,
			apperror.CodeDestinationURLUnsafe, "Destination is flagged as unsafe"))
	case errors.Is(err, link.ErrDestinationCheckUnavailable):
		response.Fail(c, apperror.New(http.StatusServiceUnavailable,
			apperror.CodeDestinationCheckUnavailable, "Could not check the destination, please try again"))
	case errors.Is(err, link.ErrLinkNotFound):
		response.Fail(c, apperror.New(http.StatusNotFound,
			apperror.CodeLinkNotFound, "Link not found"))
	case errors.Is(err, user.ErrUserNotFound):
		response.Fail(c, apperror.New(http.StatusNotFound,
			apperror.CodeUserNotFound, "User not found"))
	default:
		slog.ErrorContext(c.Request.Context(), "unexpected error",
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.Any("error", err),
		)
		response.Internal(c)
	}
}
