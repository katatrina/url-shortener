package session

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

type InsertSessionCommand struct {
	TokenHash []byte
	UserID    string
	ExpiresAt time.Time
}

func (r *Repository) Insert(ctx context.Context, arg InsertSessionCommand) (*Session, error) {
	query := `
		INSERT INTO sessions (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
		RETURNING token_hash, user_id, created_at, expires_at
	`

	rows, _ := r.db.Query(ctx, query, arg.TokenHash, arg.UserID, arg.ExpiresAt)
	sess, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Session])
	if err != nil {
		return nil, err
	}

	return &sess, nil
}

func (r *Repository) FindByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	query := `
		SELECT token_hash, user_id, created_at, expires_at
		FROM sessions
		WHERE token_hash = $1
	`

	rows, _ := r.db.Query(ctx, query, tokenHash)
	sess, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Session])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}

	return &sess, nil
}

// DeleteByTokenHash is idempotent: deleting a missing session is not an error.
func (r *Repository) DeleteByTokenHash(ctx context.Context, tokenHash []byte) error {
	query := `DELETE FROM sessions WHERE token_hash = $1`

	_, err := r.db.Exec(ctx, query, tokenHash)
	return err
}
