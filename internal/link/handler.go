package link

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/katatrina/url-shortener/internal/apperror"
	"github.com/katatrina/url-shortener/internal/click"
	"github.com/katatrina/url-shortener/internal/request"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/session"
	"github.com/katatrina/url-shortener/internal/slug"
)

type ClickRecorder interface {
	Record(e click.Event)
}

type Handler struct {
	linkSvc       *Service
	shortURLBase  string
	clickRecorder ClickRecorder
}

func NewHandler(svc *Service, shortURLBase string, clickRecorder ClickRecorder) *Handler {
	return &Handler{
		linkSvc:       svc,
		shortURLBase:  shortURLBase,
		clickRecorder: clickRecorder,
	}
}

func (h *Handler) CreateLink(c *gin.Context) error {
	ctx := c.Request.Context()

	var req CreateLinkRequest
	if err := request.ShouldBindJSON(c, &req); err != nil {
		return err
	}

	link, err := h.linkSvc.CreateLink(ctx, CreateLinkParams{
		UserID:         session.UserID(ctx),
		DestinationURL: req.DestinationURL,
		Title:          req.Title,
		Slug:           req.Slug,
	})
	if err != nil {
		return err
	}

	res := newLinkResponse(link, h.shortURLBase)

	return response.Success(c, http.StatusCreated, res)
}

func (h *Handler) ListLinks(c *gin.Context) error {
	ctx := c.Request.Context()

	links, err := h.linkSvc.ListLinks(ctx, session.UserID(ctx))
	if err != nil {
		return err
	}

	res := newListLinksResponse(links, h.shortURLBase)

	return response.Success(c, http.StatusOK, res)
}

func (h *Handler) GetLink(c *gin.Context) error {
	ctx := c.Request.Context()

	id, err := parseLinkID(c.Param("id"))
	if err != nil {
		return err
	}

	link, err := h.linkSvc.GetLink(ctx, id, session.UserID(ctx))
	if err != nil {
		return err
	}

	res := newLinkResponse(link, h.shortURLBase)

	return response.Success(c, http.StatusOK, res)
}

func (h *Handler) GetLinkStats(c *gin.Context) error {
	ctx := c.Request.Context()

	id, err := parseLinkID(c.Param("id"))
	if err != nil {
		return err
	}

	rng, err := parseStatsRange(c.Query("range"))
	if err != nil {
		return err
	}

	loc, err := parseStatsTimezone(c.Query("tz"))
	if err != nil {
		return err
	}

	stats, err := h.linkSvc.GetLinkStats(ctx, GetLinkStatsParams{
		LinkID:   id,
		UserID:   session.UserID(ctx),
		Range:    rng,
		Location: loc,
	})
	if err != nil {
		return err
	}

	res := newLinkStatsResponse(stats, rng, loc)

	return response.Success(c, http.StatusOK, res)
}

func (h *Handler) UpdateLink(c *gin.Context) error {
	ctx := c.Request.Context()

	id, err := parseLinkID(c.Param("id"))
	if err != nil {
		return err
	}

	var req UpdateLinkRequest
	if err := request.ShouldBindJSON(c, &req); err != nil {
		return err
	}

	if req.IsEmpty() {
		return apperror.New(http.StatusUnprocessableEntity, apperror.CodeValidationFailed,
			"At least one field must be provided with non-null value")
	}

	link, err := h.linkSvc.UpdateLink(ctx, UpdateLinkParams{
		ID:             id,
		UserID:         session.UserID(ctx),
		DestinationURL: req.DestinationURL,
		Title:          req.Title,
	})
	if err != nil {
		return err
	}

	res := newLinkResponse(link, h.shortURLBase)

	return response.Success(c, http.StatusOK, res)
}

func (h *Handler) DeleteLink(c *gin.Context) error {
	ctx := c.Request.Context()

	id, err := parseLinkID(c.Param("id"))
	if err != nil {
		return err
	}

	if err := h.linkSvc.DeleteLink(ctx, id, session.UserID(ctx)); err != nil {
		return err
	}

	return response.NoContent(c)
}

func (h *Handler) Redirect(c *gin.Context) {
	ctx := c.Request.Context()
	rawSlug := c.Param("slug")

	// Charset check only; length and reserved rules apply to creation, not lookup.
	if !slug.IsValid(rawSlug) {
		c.String(http.StatusNotFound, "Link not found")
		return
	}

	link, err := h.linkSvc.ResolveSlug(ctx, rawSlug)
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) {
			c.String(http.StatusNotFound, "Link not found")
			return
		}

		slog.ErrorContext(ctx, "redirect lookup failed",
			slog.String("slug", rawSlug),
			slog.Any("error", err),
		)
		c.String(http.StatusInternalServerError, "Something went wrong")
		return
	}

	c.Header("Cache-Control", "no-store")
	if link.BlockedAt != nil {
		c.Data(http.StatusForbidden, "text/html; charset=utf-8", blockedPage)
		return
	}
	c.Redirect(http.StatusFound, link.DestinationURL)

	e := click.NewEvent(link.ID, c.ClientIP(), c.Request.Referer(), c.Request.UserAgent())
	h.clickRecorder.Record(e)
}

func parseLinkID(val string) (string, error) {
	id, err := uuid.Parse(val)
	if err != nil {
		return "", ErrLinkNotFound
	}

	return id.String(), nil
}

func parseStatsRange(val string) (string, error) {
	val = strings.TrimSpace(val)
	if val == "" {
		return defaultStatsRange, nil
	}

	switch val {
	case RangeLast24Hours, RangeLast7Days, RangeLast30Days, RangeLast90Days:
		return val, nil
	}

	return "", apperror.New(http.StatusUnprocessableEntity, apperror.CodeValidationFailed,
		"Validation failed", apperror.FieldError{
			Field:   "range",
			Code:    apperror.FieldCodeInvalid,
			Message: "range must be one of: 24h, 7d, 30d, 90d",
		})
}

func parseStatsTimezone(val string) (*time.Location, error) {
	val = strings.TrimSpace(val)
	if val == "" {
		return time.UTC, nil
	}

	invalid := apperror.New(http.StatusUnprocessableEntity, apperror.CodeValidationFailed,
		"Validation failed", apperror.FieldError{
			Field:   "tz",
			Code:    apperror.FieldCodeInvalid,
			Message: "tz must be a valid IANA timezone name, e.g. Asia/Ho_Chi_Minh",
		})

	if val != "UTC" && !strings.Contains(val, "/") {
		return nil, invalid
	}

	loc, err := time.LoadLocation(val)
	if err != nil {
		return nil, invalid
	}

	return loc, nil
}
