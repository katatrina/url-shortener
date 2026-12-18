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

type Handler struct {
	linkSvc       *Service
	shortURLBase  string
	clickRecorder *click.Pipeline
	frontendURL   string
	pages         redirectPages
}

func NewHandler(
	linkSvc *Service,
	shortURLBase string,
	clickPipeline *click.Pipeline,
	frontendURL string,
) *Handler {
	return &Handler{
		linkSvc:       linkSvc,
		shortURLBase:  shortURLBase,
		clickRecorder: clickPipeline,
		frontendURL:   frontendURL,
		pages:         newRedirectPages(frontendURL),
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
		Slug:           req.Slug,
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
		h.NotFoundPage(c)
		return
	}

	link, err := h.linkSvc.ResolveSlug(ctx, rawSlug)
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) {
			h.NotFoundPage(c)
			return
		}

		slog.ErrorContext(ctx, "redirect lookup failed",
			slog.String("slug", rawSlug),
			slog.Any("error", err),
		)
		h.ServerErrorPage(c)
		return
	}

	if link.BlockedAt != nil {
		servePage(c, http.StatusForbidden, h.pages.blocked)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, link.DestinationURL)

	e := click.NewEvent(link.ID, c.ClientIP(), c.Request.Referer(), c.Request.UserAgent(), c.Request.Method == http.MethodHead)
	h.clickRecorder.Record(e)
}

// RedirectToFrontend sends visitors of the redirect host's root path to the frontend.
func (h *Handler) RedirectToFrontend(c *gin.Context) {
	c.Redirect(http.StatusFound, h.frontendURL)
}

func (h *Handler) NotFoundPage(c *gin.Context) {
	servePage(c, http.StatusNotFound, h.pages.notFound)
}

func (h *Handler) ServerErrorPage(c *gin.Context) {
	servePage(c, http.StatusInternalServerError, h.pages.serverError)
}

// servePage is not cached: a missing slug may be created later, and an error should clear on the next try.
func servePage(c *gin.Context, status int, page []byte) {
	c.Header("Cache-Control", "no-store")
	c.Data(status, "text/html; charset=utf-8", page)
	c.Abort()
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
