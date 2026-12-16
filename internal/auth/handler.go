package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/ratelimit"
	"github.com/katatrina/url-shortener/internal/request"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/session"
	"github.com/katatrina/url-shortener/internal/user"
)

type Handler struct {
	authSvc                         *Service
	loginPerEmailLimiter            ratelimit.Limiter
	signupMailPerEmailMinuteLimiter ratelimit.Limiter
	signupMailPerEmailDayLimiter    ratelimit.Limiter
	signupMailPerIPDayLimiter       ratelimit.Limiter
	loginGuard                      *LoginGuard
	captchaVerifier                 CaptchaVerifier
	googleLoginPerIPLimiter         ratelimit.Limiter
	googleClient                    GoogleClient
	frontendURL                     string
}

func NewHandler(
	authSvc *Service,
	loginPerEmailLimiter ratelimit.Limiter,
	signupMailPerEmailMinuteLimiter ratelimit.Limiter,
	signupMailPerEmailDayLimiter ratelimit.Limiter,
	signupMailPerIPDayLimiter ratelimit.Limiter,
	loginGuard *LoginGuard,
	captchaVerifier CaptchaVerifier,
	googleLoginPerIPLimiter ratelimit.Limiter,
	googleClient GoogleClient,
	frontendURL string,
) *Handler {
	return &Handler{
		authSvc:                         authSvc,
		loginPerEmailLimiter:            loginPerEmailLimiter,
		signupMailPerEmailMinuteLimiter: signupMailPerEmailMinuteLimiter,
		signupMailPerEmailDayLimiter:    signupMailPerEmailDayLimiter,
		signupMailPerIPDayLimiter:       signupMailPerIPDayLimiter,
		loginGuard:                      loginGuard,
		captchaVerifier:                 captchaVerifier,
		googleLoginPerIPLimiter:         googleLoginPerIPLimiter,
		googleClient:                    googleClient,
		frontendURL:                     strings.TrimRight(frontendURL, "/"),
	}
}

// SendSignupCode mails the code the signup step needs.
func (h *Handler) SendSignupCode(c *gin.Context) error {
	var req SendSignupCodeRequest
	if err := request.ShouldBindJSON(c, &req); err != nil {
		return err
	}

	ctx, ip := c.Request.Context(), c.ClientIP()
	if appErr := requireCaptcha(ctx, h.captchaVerifier, req.CaptchaToken, signupCaptchaAction, ip); appErr != nil {
		return appErr
	}
	if err := h.authSvc.EnsureEmailAvailable(ctx, req.Email); err != nil {
		return err
	}
	if appErr := h.takeSignupMailQuota(ip, req.Email); appErr != nil {
		return appErr
	}

	ticket, err := h.authSvc.SendSignupCode(ctx, req.Email)
	if err != nil {
		return err
	}

	return response.Success(c, http.StatusAccepted, SignupCodeResponse{Ticket: ticket})
}

// ResendSignupCode mails a fresh code for a ticket. It needs no captcha: the
// ticket already cost one and only mails the same email.
func (h *Handler) ResendSignupCode(c *gin.Context) error {
	var req ResendSignupCodeRequest
	if err := request.ShouldBindJSON(c, &req); err != nil {
		return err
	}

	ctx := c.Request.Context()
	// Another tab or device may have finished signing up, which drops the ticket.
	if err := h.authSvc.EnsureEmailAvailable(ctx, req.Email); err != nil {
		return err
	}
	// Checked before the quota, so a made-up ticket can't use up someone's mails.
	if err := h.authSvc.CheckSignupTicket(ctx, req.Email, req.Ticket); err != nil {
		return err
	}
	if appErr := h.takeSignupMailQuota(c.ClientIP(), req.Email); appErr != nil {
		return appErr
	}

	if err := h.authSvc.ResendSignupCode(ctx, req.Email, req.Ticket); err != nil {
		return err
	}

	return response.NoContent(c)
}

// takeSignupMailQuota counts one mail right before it is sent. It isn't given back
// if sending fails, since the provider may have counted it anyway.
func (h *Handler) takeSignupMailQuota(ip, email string) *apperror.AppError {
	emailKey := strings.ToLower(email)
	if ok, wait := h.signupMailPerEmailMinuteLimiter.Allow(emailKey); !ok {
		return apperror.RateLimited(wait)
	}
	if ok, wait := h.signupMailPerIPDayLimiter.Allow(ip); !ok {
		return apperror.RateLimited(wait)
	}
	if ok, wait := h.signupMailPerEmailDayLimiter.Allow(emailKey); !ok {
		return apperror.RateLimited(wait)
	}
	return nil
}

func (h *Handler) Signup(c *gin.Context) error {
	// Binding checks the password too, so a bad one doesn't use up the code.
	var req SignupRequest
	if err := request.ShouldBindJSON(c, &req); err != nil {
		return err
	}

	result, err := h.authSvc.Signup(c.Request.Context(), SignupParams(req))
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

	ip, emailKey := c.ClientIP(), strings.ToLower(req.Email)

	// Checked before the email limit, so requests without a captcha can't use up the owner's logins.
	if appErr := h.loginGuard.CheckCaptcha(c.Request.Context(), ip, emailKey, req.CaptchaToken); appErr != nil {
		return appErr
	}

	// Checked before the password check so a throttled email costs no bcrypt.
	if ok, wait := h.loginPerEmailLimiter.Allow(emailKey); !ok {
		return apperror.RateLimited(wait)
	}

	result, err := h.authSvc.Login(c.Request.Context(), LoginParams{Email: req.Email, Password: req.Password})
	// Unknown emails count the same, so the captcha reveals no accounts.
	if errors.Is(err, ErrCredentialsIncorrect) && h.loginGuard.RecordFailure(ip, emailKey) {
		c.Header("Captcha-Required-Next-Time", "true")
	}
	if err != nil {
		return err
	}

	h.loginGuard.RecordSuccess(emailKey)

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
