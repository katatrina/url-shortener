package user

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/session"
)

type Handler struct {
	userSvc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{userSvc: svc}
}

func (h *Handler) GetMe(c *gin.Context) error {
	ctx := c.Request.Context()
	user, err := h.userSvc.GetUserByID(ctx, session.UserID(ctx))
	if err != nil {
		return err
	}

	res := NewUserResponse(user)

	return response.Success(c, http.StatusOK, res)
}
