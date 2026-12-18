package link

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db}
}

type InsertLinkCommand struct {
	ID             string
	UserID         string
	Slug           string
	DestinationURL string
	Title          string
	IsCustomSlug   bool
}

func (r *Repository) Insert(ctx context.Context, arg InsertLinkCommand) (*Link, error) {
	query := `
		INSERT INTO links (id, user_id, slug, destination_url, title, is_custom_slug)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, slug, destination_url, title, is_custom_slug, blocked_at, created_at, updated_at,
		          0 AS clicks
	`

	rows, _ := r.db.Query(ctx, query,
		arg.ID, arg.UserID, arg.Slug, arg.DestinationURL, arg.Title, arg.IsCustomSlug,
	)

	link, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Link])
	if err != nil {
		if isSlugConflict(err) {
			return nil, ErrSlugExists
		}
		return nil, err
	}

	return &link, nil
}

// isSlugConflict reports whether err is a violation of the unique slug index.
func isSlugConflict(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.Code == "23505" && pgErr.ConstraintName == "links_slug_lower_key"
}

func (r *Repository) FindByIDAndUserID(ctx context.Context, id, userID string) (*Link, error) {
	query := `
		SELECT l.id, l.user_id, l.slug, l.destination_url, l.title, l.is_custom_slug, l.blocked_at, l.created_at, l.updated_at,
		       (SELECT count(*) FROM clicks WHERE clicks.link_id = l.id AND NOT is_bot) AS clicks
		FROM links l
		WHERE l.id = $1 AND l.user_id = $2
	`

	rows, _ := r.db.Query(ctx, query, id, userID)
	link, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Link])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLinkNotFound
		}
		return nil, err
	}

	return &link, nil
}

func (r *Repository) FindRowByIDAndUserID(ctx context.Context, id, userID string) (*LinkRow, error) {
	query := `
		SELECT id, user_id, slug, destination_url, title, is_custom_slug, blocked_at, created_at, updated_at
		FROM links
		WHERE id = $1 AND user_id = $2
	`

	rows, _ := r.db.Query(ctx, query, id, userID)
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[LinkRow])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLinkNotFound
		}
		return nil, err
	}

	return &row, nil
}

func (r *Repository) FindRowBySlug(ctx context.Context, slug string) (*LinkRow, error) {
	query := `
		SELECT id, user_id, slug, destination_url, title, is_custom_slug, blocked_at, created_at, updated_at
		FROM links
		WHERE lower(slug) = lower($1)
	`

	rows, _ := r.db.Query(ctx, query, slug)
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[LinkRow])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLinkNotFound
		}
		return nil, err
	}

	return &row, nil
}

func (r *Repository) List(ctx context.Context, userID string) ([]Link, error) {
	query := `
		SELECT l.id, l.user_id, l.slug, l.destination_url, l.title, l.is_custom_slug, l.blocked_at, l.created_at, l.updated_at,
		       -- A blocked link exposes no click data.
		       CASE WHEN l.blocked_at IS NULL
		            THEN (SELECT count(*) FROM clicks WHERE clicks.link_id = l.id AND NOT is_bot)
		            ELSE 0
		       END AS clicks
		FROM links l
		WHERE l.user_id = $1
		ORDER BY l.created_at DESC
	`

	rows, _ := r.db.Query(ctx, query, userID)
	return pgx.CollectRows(rows, pgx.RowToStructByName[Link])
}

func (r *Repository) Count(ctx context.Context, userID string) (int64, error) {
	query := `SELECT count(*) FROM links WHERE user_id = $1`

	var count int64
	if err := r.db.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, err
	}

	return count, nil
}

type UpdateLinkCommand struct {
	ID             string
	UserID         string
	DestinationURL *string // nil = unchanged
	Title          *string // nil = unchanged, "" = clear
	Slug           *string // nil = unchanged
	IsCustomSlug   *bool   // nil = unchanged
}

// IsEmpty reports whether there is nothing to change.
func (c UpdateLinkCommand) IsEmpty() bool {
	return c == UpdateLinkCommand{ID: c.ID, UserID: c.UserID}
}

func (r *Repository) Update(ctx context.Context, arg UpdateLinkCommand) (*Link, error) {
	query := `
		UPDATE links
		SET destination_url = COALESCE($3, destination_url),
		    title           = COALESCE($4, title),
		    slug            = COALESCE($5, slug),
		    is_custom_slug  = COALESCE($6, is_custom_slug),
		    updated_at      = now()
		WHERE id = $1 AND user_id = $2 AND blocked_at IS NULL
		RETURNING id, user_id, slug, destination_url, title, is_custom_slug, blocked_at, created_at, updated_at,
		          (SELECT count(*) FROM clicks WHERE clicks.link_id = links.id AND NOT is_bot) AS clicks
	`

	rows, _ := r.db.Query(ctx, query,
		arg.ID, arg.UserID, arg.DestinationURL, arg.Title, arg.Slug, arg.IsCustomSlug,
	)
	link, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Link])
	if err != nil {
		if isSlugConflict(err) {
			return nil, ErrSlugExists
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLinkNotFound
		}
		return nil, err
	}

	return &link, nil
}

func (r *Repository) Delete(ctx context.Context, id, userID string) error {
	// A blocked link can't be deleted: it keeps its slug and click history until it's reviewed.
	query := `DELETE FROM links WHERE id = $1 AND user_id = $2 AND blocked_at IS NULL`

	tag, err := r.db.Exec(ctx, query, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrLinkNotFound
	}

	return nil
}
