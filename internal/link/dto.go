package link

import (
	"strings"
	"time"
)

type CreateLinkRequest struct {
	DestinationURL string  `json:"destinationUrl" validate:"required,http_url,max=2048"`
	Title          string  `json:"title" validate:"omitempty,max=255"`
	Slug           *string `json:"slug" validate:"omitnil,min=4,max=30,slug,startsnotwith=_"`
}

func (r *CreateLinkRequest) Normalize() {
	r.DestinationURL = strings.TrimSpace(r.DestinationURL)
	r.Title = strings.TrimSpace(r.Title)
	if r.Slug != nil {
		r.Slug = new(strings.TrimSpace(*r.Slug))
	}
}

type LinkResponse struct {
	ID             string     `json:"id"`
	UserID         string     `json:"userId"`
	Slug           string     `json:"slug"`
	ShortURL       string     `json:"shortUrl"`
	DestinationURL string     `json:"destinationUrl"`
	Title          string     `json:"title"`
	IsCustomSlug   bool       `json:"isCustomSlug"`
	BlockedAt      *time.Time `json:"blockedAt"`
	Clicks         int64      `json:"clicks"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type ListLinksResponse struct {
	Items []LinkResponse `json:"items"`
}

const defaultStatsRange = RangeLast7Days

type ClickSummaryResponse struct {
	Clicks         int64  `json:"clicks"`
	PreviousClicks *int64 `json:"previousClicks"`
}

type TimePointResponse struct {
	Timestamp time.Time `json:"timestamp"`
	Clicks    int64     `json:"clicks"`
}

const unknownDimension = "(unknown)"

type DimensionCountResponse struct {
	Value  string `json:"value"`
	Clicks int64  `json:"clicks"`
}

type LinkStatsResponse struct {
	ID           string    `json:"id"`
	Range        string    `json:"range"`
	Timezone     string    `json:"timezone"`
	Granularity  string    `json:"granularity"`
	From         time.Time `json:"from"`
	To           time.Time `json:"to"`
	PreviousFrom time.Time `json:"previousFrom"`
	PreviousTo   time.Time `json:"previousTo"`

	Summary      ClickSummaryResponse     `json:"summary"`
	Timeseries   []TimePointResponse      `json:"timeseries"`
	TopCountries []DimensionCountResponse `json:"topCountries"`
	TopReferrers []DimensionCountResponse `json:"topReferrers"`
}

type UpdateLinkRequest struct {
	DestinationURL *string `json:"destinationUrl" validate:"omitnil,http_url,max=2048"`
	Title          *string `json:"title" validate:"omitnil,max=255"`
	Slug           *string `json:"slug" validate:"omitnil,min=4,max=30,slug,startsnotwith=_"`
}

func (r *UpdateLinkRequest) Normalize() {
	if r.DestinationURL != nil {
		r.DestinationURL = new(strings.TrimSpace(*r.DestinationURL))
	}
	if r.Title != nil {
		r.Title = new(strings.TrimSpace(*r.Title))
	}
	if r.Slug != nil {
		r.Slug = new(strings.TrimSpace(*r.Slug))
	}
}

func (r *UpdateLinkRequest) IsEmpty() bool {
	return r.DestinationURL == nil && r.Title == nil && r.Slug == nil
}

func newLinkResponse(l *Link, shortURLBase string) LinkResponse {
	return LinkResponse{
		ID:             l.ID,
		UserID:         l.UserID,
		Slug:           l.Slug,
		ShortURL:       shortURLBase + "/" + l.Slug,
		DestinationURL: l.DestinationURL,
		Title:          l.Title,
		IsCustomSlug:   l.IsCustomSlug,
		BlockedAt:      utcOrNil(l.BlockedAt),
		Clicks:         l.Clicks,
		CreatedAt:      l.CreatedAt.UTC(),
		UpdatedAt:      l.UpdatedAt.UTC(),
	}
}

func utcOrNil(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	return new(t.UTC())
}

func newListLinksResponse(links []Link, shortURLBase string) ListLinksResponse {
	items := make([]LinkResponse, 0, len(links))
	for i := range links {
		items = append(items, newLinkResponse(&links[i], shortURLBase))
	}
	return ListLinksResponse{Items: items}
}

func newLinkStatsResponse(s *LinkStats, rng string, loc *time.Location) LinkStatsResponse {
	timeseries := make([]TimePointResponse, 0, len(s.Timeseries))
	for _, p := range s.Timeseries {
		timeseries = append(timeseries, TimePointResponse{
			Timestamp: p.Bucket.In(loc),
			Clicks:    p.Clicks,
		})
	}

	return LinkStatsResponse{
		ID:           s.LinkID,
		Range:        rng,
		Timezone:     loc.String(),
		Granularity:  s.Granularity,
		From:         s.From.In(loc),
		To:           s.To.In(loc),
		PreviousFrom: s.PreviousFrom.In(loc),
		PreviousTo:   s.PreviousTo.In(loc),
		Summary: ClickSummaryResponse{
			Clicks:         s.Clicks,
			PreviousClicks: s.PreviousClicks,
		},
		Timeseries:   timeseries,
		TopCountries: newDimensionCountResponse(s.TopCountries),
		TopReferrers: newDimensionCountResponse(s.TopReferrers),
	}
}

func newDimensionCountResponse(in []DimensionCount) []DimensionCountResponse {
	out := make([]DimensionCountResponse, 0, len(in))
	for _, d := range in {
		value := unknownDimension
		if d.Value != nil {
			value = *d.Value
		}
		out = append(out, DimensionCountResponse{Value: value, Clicks: d.Clicks})
	}
	return out
}
