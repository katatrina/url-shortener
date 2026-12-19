package link

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const clickStatsSummary = `
	SELECT count(*) FILTER (WHERE clicked_at >= $2 AND clicked_at < $3) AS clicks,
	       count(*) FILTER (WHERE clicked_at >= $4 AND clicked_at < $5) AS previous_clicks,
	       count(*)                                                     AS total_clicks
	FROM clicks
	WHERE link_id = $1 AND NOT is_bot
`

const clickStatsTimeseries = `
	WITH agg AS (
	    SELECT date_trunc($4::text, clicked_at, $5::text) AS bucket,
	           count(*)                                   AS clicks
	    FROM clicks
	    WHERE link_id = $1 AND clicked_at >= $2 AND clicked_at < $3 AND NOT is_bot
	    GROUP BY 1
	)
	SELECT series.bucket,
	       COALESCE(agg.clicks, 0) AS clicks
	FROM generate_series($2::timestamptz, $3::timestamptz, ('1 ' || $4::text)::interval, $5::text) AS series(bucket)
	         LEFT JOIN agg ON agg.bucket = series.bucket
	ORDER BY series.bucket
`

const clickStatsTopCountries = `
	SELECT country_code AS value, count(*) AS clicks
	FROM clicks
	WHERE link_id = $1 AND clicked_at >= $2 AND clicked_at < $3 AND NOT is_bot
	GROUP BY 1
	ORDER BY clicks DESC, value NULLS LAST
	LIMIT $4
`

const clickStatsTopReferrers = `
	SELECT referrer_host AS value, count(*) AS clicks
	FROM clicks
	WHERE link_id = $1 AND clicked_at >= $2 AND clicked_at < $3 AND NOT is_bot
	GROUP BY 1
	ORDER BY clicks DESC, value NULLS LAST
	LIMIT $4
`

type ClickStatsQuery struct {
	LinkID       string
	From         time.Time
	To           time.Time
	PreviousFrom time.Time
	PreviousTo   time.Time
	Bucket       string
	Timezone     string
	TopN         int
}

type ClickStats struct {
	LinkID       string
	Summary      ClickSummary
	Timeseries   []TimePoint
	TopCountries []DimensionCount
	TopReferrers []DimensionCount
}

func (r *Repository) AggregateClicks(ctx context.Context, arg ClickStatsQuery) (*ClickStats, error) {
	stats := ClickStats{LinkID: arg.LinkID}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	rows, _ := tx.Query(ctx, clickStatsSummary, arg.LinkID, arg.From, arg.To, arg.PreviousFrom, arg.PreviousTo)
	stats.Summary, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[ClickSummary])
	if err != nil {
		return nil, err
	}

	rows, _ = tx.Query(ctx, clickStatsTimeseries, arg.LinkID, arg.From, arg.To, arg.Bucket, arg.Timezone)
	stats.Timeseries, err = pgx.CollectRows(rows, pgx.RowToStructByName[TimePoint])
	if err != nil {
		return nil, err
	}

	rows, _ = tx.Query(ctx, clickStatsTopCountries, arg.LinkID, arg.From, arg.To, arg.TopN)
	stats.TopCountries, err = pgx.CollectRows(rows, pgx.RowToStructByName[DimensionCount])
	if err != nil {
		return nil, err
	}

	rows, _ = tx.Query(ctx, clickStatsTopReferrers, arg.LinkID, arg.From, arg.To, arg.TopN)
	stats.TopReferrers, err = pgx.CollectRows(rows, pgx.RowToStructByName[DimensionCount])
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &stats, nil
}
