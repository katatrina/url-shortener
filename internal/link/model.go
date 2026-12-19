package link

import "time"

const (
	RangeLast24Hours = "24h"
	RangeLast7Days   = "7d"
	RangeLast30Days  = "30d"
	RangeLast90Days  = "90d"
)

const (
	BucketHour = "hour"
	BucketDay  = "day"
)

// LinkRow mirrors one row of the links table.
type LinkRow struct {
	ID             string     `db:"id"`
	UserID         string     `db:"user_id"`
	Slug           string     `db:"slug"`
	DestinationURL string     `db:"destination_url"`
	Title          string     `db:"title"`
	IsCustomSlug   bool       `db:"is_custom_slug"`
	BlockedAt      *time.Time `db:"blocked_at"` // set when the destination is found to be unsafe
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at"`
}

// Link is a link with its all-time click count.
type Link struct {
	LinkRow
	Clicks int64 `db:"clicks"`
}

type ClickSummary struct {
	Clicks         int64 `db:"clicks"`
	PreviousClicks int64 `db:"previous_clicks"`
	// TotalClicks is all-time.
	TotalClicks int64 `db:"total_clicks"`
}

type TimePoint struct {
	Bucket time.Time `db:"bucket"`
	Clicks int64     `db:"clicks"`
}

type DimensionCount struct {
	Value  *string `db:"value"`
	Clicks int64   `db:"clicks"`
}
