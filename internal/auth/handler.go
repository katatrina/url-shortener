package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/request"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/session"
	"github.com/katatrina/url-shortener/internal/user"
)

type Handler struct {
	authSvc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{authSvc: svc}
}

func (h *Handler) Signup(c *gin.Context) error {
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

	result, err := h.authSvc.Login(c.Request.Context(), LoginParams(req))
	if err != nil {
		return err
	}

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
