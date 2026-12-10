package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/ratelimit"
	"github.com/katatrina/url-shortener/internal/request"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/session"
	"github.com/katatrina/url-shortener/internal/turnstile"
	"github.com/katatrina/url-shortener/internal/user"
)

type Handler struct {
	authSvc           *Service
	loginEmailLimiter ratelimit.Limiter
	loginGuard        *LoginGuard
	captchaVerifier   turnstile.Verifier
}

func NewHandler(authSvc *Service, loginEmailLimiter ratelimit.Limiter, loginGuard *LoginGuard, captchaVerifier turnstile.Verifier) *Handler {
	return &Handler{
		authSvc,
		loginEmailLimiter,
		loginGuard,
		captchaVerifier,
	}
}

func (h *Handler) Signup(c *gin.Context) error {
	var req SignupRequest
	if err := request.ShouldBindJSON(c, &req); err != nil {
		return err
	}

	// Before the service so a bot without a token costs no bcrypt.
	if appErr := turnstile.Check(c.Request.Context(), h.captchaVerifier, req.TurnstileToken, "signup", c.ClientIP()); appErr != nil {
		return appErr
	}

	result, err := h.authSvc.Signup(c.Request.Context(), SignupParams{Email: req.Email, Password: req.Password})
	if err != nil {
		return err
	}

	session.SetCookie(c.Writer, result.SessionToken, result.SessionExpiresAt)

	return response.Success(c, http.StatusCreated, user.NewUserResponse(result.User))
}

func (h *Handler) Login(c *gin.Context) error {
	var req LoginRequest
	if err := request.ShouldBindJSON(c, &req); err != nil {
		return err
	}

	// Checked before the password check so a throttled email costs no bcrypt.
	if ok, wait := h.loginEmailLimiter.Allow(req.Email); !ok {
		return apperror.RateLimited(wait)
	}

	ip := c.ClientIP()
	if appErr := h.loginGuard.Check(c.Request.Context(), ip, req.Email, req.TurnstileToken); appErr != nil {
		return appErr
	}

	result, err := h.authSvc.Login(c.Request.Context(), LoginParams{Email: req.Email, Password: req.Password})
	if errors.Is(err, ErrCredentialsIncorrect) {
		// Unknown emails count the same, so the captcha reveals no accounts.
		appErr := apperror.New(http.StatusUnauthorized, apperror.CodeCredentialsIncorrect, "Incorrect email or password")
		appErr.CaptchaRequired = h.loginGuard.RecordFailure(ip, req.Email)
		return appErr
	}
	if err != nil {
		return err
	}

	h.loginGuard.RecordSuccess(req.Email)

	session.SetCookie(c.Writer, result.SessionToken, result.SessionExpiresAt)

	return response.Success(c, http.StatusOK, user.NewUserResponse(result.User))
}

// Logout always answers 204, with or without a session.
func (h *Handler) Logout(c *gin.Context) error {
	// Clear first so the browser ends logged out even if revocation fails.
	session.ClearCookie(c.Writer)

	if token, ok := session.TokenFromRequest(c.Request); ok {
		if err := h.authSvc.Logout(c.Request.Context(), token); err != nil {
			return err
		}
	}

	return response.NoContent(c)
}
