package link

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/katatrina/url-shortener/internal/slug"
)

const maxSlugRetries = 3

const topDimensionLimit = 5

// ThreatLookup looks up a destination in a threat list such as Google Safe Browsing.
type ThreatLookup interface {
	IsUnsafe(ctx context.Context, url string) (bool, error)
}

type Service struct {
	linkRepo        *Repository
	maxLinksPerUser int
	threatLookup    ThreatLookup
	blockedDomains  []string
}

// NewService builds the link service. ownDomains are the service's own domains, which links may not point to.
func NewService(
	linkRepo *Repository,
	maxLinksPerUser int,
	threatLookup ThreatLookup,
	ownDomains []string,
) *Service {
	return &Service{
		linkRepo:        linkRepo,
		maxLinksPerUser: maxLinksPerUser,
		threatLookup:    threatLookup,
		blockedDomains:  slices.Concat(ownDomains, shortenerDomains),
	}
}

type CreateLinkParams struct {
	UserID         string
	DestinationURL string
	Title          string
	Slug           *string
}

func (s *Service) CreateLink(ctx context.Context, arg CreateLinkParams) (*Link, error) {
	// There is a very little chance of race condition here. But it's fine.
	count, err := s.linkRepo.Count(ctx, arg.UserID)
	if err != nil {
		return nil, fmt.Errorf("count user links: %w", err)
	}
	if count >= int64(s.maxLinksPerUser) {
		return nil, ErrLinkQuotaExceeded
	}

	if err := s.checkDestination(ctx, arg.DestinationURL, false); err != nil {
		return nil, err
	}

	if arg.Slug != nil {
		return s.createWithCustomSlug(ctx, arg)
	}
	return s.createWithGeneratedSlug(ctx, arg)
}

// checkDestination rejects destinations links may not point to. When the threat lookup itself fails,
// failClosed decides: true returns ErrDestinationCheckUnavailable, false lets the URL through.
func (s *Service) checkDestination(ctx context.Context, destinationURL string, failClosed bool) error {
	if err := checkDestinationRules(destinationURL, s.blockedDomains); err != nil {
		return err
	}

	unsafe, err := s.threatLookup.IsUnsafe(ctx, destinationURL)
	if err != nil {
		if failClosed {
			slog.WarnContext(ctx, "threat lookup failed, rejecting update", slog.Any("error", err))
			return ErrDestinationCheckUnavailable
		}
		// Fail open: an outage of the lookup service shouldn't stop link creation.
		// Error level, since every failure is a link that skipped the check.
		slog.ErrorContext(ctx, "threat lookup failed, allowing link", slog.Any("error", err))
		return nil
	}
	if unsafe {
		return ErrDestinationURLUnsafe
	}
	return nil
}

func (s *Service) createWithGeneratedSlug(ctx context.Context, arg CreateLinkParams) (*Link, error) {
	for attempt := range maxSlugRetries {
		generatedSlug := slug.Generate()
		id, _ := uuid.NewV7()

		link, err := s.linkRepo.Insert(ctx, InsertLinkCommand{
			ID:             id.String(),
			UserID:         arg.UserID,
			Slug:           generatedSlug,
			DestinationURL: arg.DestinationURL,
			Title:          arg.Title,
			IsCustomSlug:   false,
		})
		if err != nil {
			if errors.Is(err, ErrSlugExists) {
				slog.WarnContext(ctx, "slug collision, retrying",
					slog.String("slug", generatedSlug),
					slog.Int("attempt", attempt+1),
				)
				continue
			}
			return nil, fmt.Errorf("insert link: %w", err)
		}

		return link, nil
	}

	return nil, fmt.Errorf("generate unique slug: %d retries exhausted", maxSlugRetries)
}

func (s *Service) createWithCustomSlug(ctx context.Context, arg CreateLinkParams) (*Link, error) {
	if isReservedSlug(*arg.Slug) {
		return nil, ErrSlugExists
	}

	id, _ := uuid.NewV7()
	link, err := s.linkRepo.Insert(ctx, InsertLinkCommand{
		ID:             id.String(),
		UserID:         arg.UserID,
		Slug:           *arg.Slug,
		DestinationURL: arg.DestinationURL,
		Title:          arg.Title,
		IsCustomSlug:   true,
	})
	if err != nil {
		return nil, fmt.Errorf("insert link: %w", err)
	}

	return link, nil
}

func (s *Service) ResolveSlug(ctx context.Context, slug string) (*LinkRow, error) {
	row, err := s.linkRepo.FindRowBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("find link row by slug: %w", err)
	}

	return row, nil
}

func (s *Service) ListLinks(ctx context.Context, userID string) ([]Link, error) {
	links, err := s.linkRepo.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}

	return links, nil
}

func (s *Service) GetLink(ctx context.Context, id, userID string) (*Link, error) {
	link, err := s.linkRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("find link: %w", err)
	}
	// A blocked link stays in the list so its owner sees it, but has no detail or stats.
	if link.BlockedAt != nil {
		return nil, ErrLinkNotFound
	}

	return link, nil
}

type GetLinkStatsParams struct {
	LinkID   string
	UserID   string
	Range    string
	Location *time.Location
}

type LinkStats struct {
	LinkID       string
	From         time.Time
	To           time.Time
	PreviousFrom time.Time
	PreviousTo   time.Time
	Granularity  string

	Clicks         int64
	PreviousClicks *int64
	TotalClicks    int64

	Timeseries   []TimePoint
	TopCountries []DimensionCount
	TopReferrers []DimensionCount
}

func (s *Service) GetLinkStats(ctx context.Context, arg GetLinkStatsParams) (*LinkStats, error) {
	row, err := s.linkRepo.FindRowByIDAndUserID(ctx, arg.LinkID, arg.UserID)
	if err != nil {
		return nil, fmt.Errorf("find link row: %w", err)
	}
	if row.BlockedAt != nil {
		return nil, ErrLinkNotFound
	}

	window, ok := newStatsWindow(arg.Range, arg.Location)
	if !ok {
		return nil, fmt.Errorf("unsupported stats range %q", arg.Range)
	}

	clickStats, err := s.linkRepo.AggregateClicks(ctx, ClickStatsQuery{
		LinkID:       arg.LinkID,
		From:         window.From,
		To:           window.To,
		PreviousFrom: window.PreviousFrom,
		PreviousTo:   window.PreviousTo,
		Bucket:       window.Bucket,
		Timezone:     arg.Location.String(),
		TopN:         topDimensionLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("aggregate clicks: %w", err)
	}

	linkStats := &LinkStats{
		LinkID:       clickStats.LinkID,
		From:         window.From,
		To:           window.To,
		PreviousFrom: window.PreviousFrom,
		PreviousTo:   window.PreviousTo,
		Granularity:  window.Bucket,
		Clicks:       clickStats.Summary.Clicks,
		TotalClicks:  clickStats.Summary.TotalClicks,
		Timeseries:   clickStats.Timeseries,
		TopCountries: clickStats.TopCountries,
		TopReferrers: clickStats.TopReferrers,
	}
	if !row.CreatedAt.After(window.PreviousFrom) {
		linkStats.PreviousClicks = &clickStats.Summary.PreviousClicks
	}

	return linkStats, nil
}

type statsWindow struct {
	From, To                 time.Time
	PreviousFrom, PreviousTo time.Time
	Bucket                   string
}

func newStatsWindow(rng string, loc *time.Location) (statsWindow, bool) {
	now := time.Now().In(loc)

	switch rng {
	case RangeLast24Hours:
		startOfHour := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, loc)
		from := startOfHour.Add(-23 * time.Hour)
		return statsWindow{
			From:         from,
			To:           now,
			PreviousFrom: from.Add(-24 * time.Hour),
			PreviousTo:   now.Add(-24 * time.Hour),
			Bucket:       BucketHour,
		}, true
	case RangeLast7Days:
		return newDayStatsWindow(now, 7, loc), true
	case RangeLast30Days:
		return newDayStatsWindow(now, 30, loc), true
	case RangeLast90Days:
		return newDayStatsWindow(now, 90, loc), true
	}

	return statsWindow{}, false
}

func newDayStatsWindow(now time.Time, days int, loc *time.Location) statsWindow {
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	from := startOfDay.AddDate(0, 0, -(days - 1))

	return statsWindow{
		From:         from,
		To:           now,
		PreviousFrom: from.AddDate(0, 0, -days),
		PreviousTo:   now.AddDate(0, 0, -days),
		Bucket:       BucketDay,
	}
}

type UpdateLinkParams struct {
	ID             string
	UserID         string
	DestinationURL *string // nil = unchanged
	Title          *string // nil = unchanged, "" = clear
	Slug           *string // nil = unchanged
}

func (s *Service) UpdateLink(ctx context.Context, arg UpdateLinkParams) (*Link, error) {
	row, err := s.linkRepo.FindRowByIDAndUserID(ctx, arg.ID, arg.UserID)
	if err != nil {
		return nil, fmt.Errorf("find link row: %w", err)
	}
	if row.BlockedAt != nil {
		return nil, ErrLinkNotFound
	}

	// Rejects a bad slug before the destination check, which calls an external service.
	cmd, err := newUpdateLinkCommand(row, arg)
	if err != nil {
		return nil, err
	}
	if cmd.IsEmpty() {
		return s.GetLink(ctx, arg.ID, arg.UserID)
	}

	if cmd.DestinationURL != nil {
		// Fail closed: the link may already be shared, and it keeps working with its old destination.
		if err := s.checkDestination(ctx, *cmd.DestinationURL, true); err != nil {
			if errors.Is(err, ErrDestinationURLUnsafe) {
				slog.WarnContext(ctx, "update to unsafe destination rejected",
					slog.String("user_id", arg.UserID),
					slog.String("link_id", arg.ID),
				)
			}
			return nil, err
		}
	}

	link, err := s.linkRepo.Update(ctx, cmd)
	if err != nil {
		return nil, fmt.Errorf("update link: %w", err)
	}

	return link, nil
}

// newUpdateLinkCommand keeps only the fields of arg that differ from the stored row.
// It returns ErrSlugExists when the slug changes to a reserved word.
// A DestinationURL in the result must be checked before it is written.
func newUpdateLinkCommand(cur *LinkRow, arg UpdateLinkParams) (UpdateLinkCommand, error) {
	cmd := UpdateLinkCommand{ID: arg.ID, UserID: arg.UserID}

	if arg.Title != nil && *arg.Title != cur.Title {
		cmd.Title = arg.Title
	}
	if arg.DestinationURL != nil && *arg.DestinationURL != cur.DestinationURL {
		cmd.DestinationURL = arg.DestinationURL
	}
	if arg.Slug != nil && *arg.Slug != cur.Slug {
		// Slugs are case-insensitive, so a new casing is still the link's own slug.
		if !strings.EqualFold(*arg.Slug, cur.Slug) && isReservedSlug(*arg.Slug) {
			return UpdateLinkCommand{}, ErrSlugExists
		}
		cmd.Slug = arg.Slug
		cmd.IsCustomSlug = new(true)
	}

	return cmd, nil
}

func (s *Service) DeleteLink(ctx context.Context, id, userID string) error {
	if err := s.linkRepo.Delete(ctx, id, userID); err != nil {
		return fmt.Errorf("delete link: %w", err)
	}

	return nil
}
