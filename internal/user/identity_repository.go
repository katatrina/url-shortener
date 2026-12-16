package user

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// IdentityProvider is an outside service that signs users in.
type IdentityProvider string

const IdentityProviderGoogle IdentityProvider = "googleauth"

// Identity is an account at a provider. Subject is the provider's own ID for it.
type Identity struct {
	Provider IdentityProvider
	Subject  string
}

func (r *Repository) FindByIdentity(ctx context.Context, identity Identity) (*User, error) {
	query := `
		SELECT u.id, u.email, u.full_name, u.password_hash, u.created_at, u.updated_at
		FROM users u
		JOIN user_identities i ON i.user_id = u.id
		WHERE i.provider = $1 AND i.subject = $2
	`

	rows, _ := r.db.Query(ctx, query, string(identity.Provider), identity.Subject)
	user, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[User])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	return &user, nil
}

const insertIdentityQuery = `
	INSERT INTO user_identities (provider, subject, user_id)
	VALUES ($1, $2, $3)
`

// InsertIdentity links identity to an existing user.
func (r *Repository) InsertIdentity(ctx context.Context, userID string, identity Identity) error {
	_, err := r.db.Exec(ctx, insertIdentityQuery, string(identity.Provider), identity.Subject, userID)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		if pgErr.Code == "23505" && pgErr.ConstraintName == "user_identities_user_id_provider_key" {
			return ErrProviderAlreadyLinked
		}
	}

	return err
}

type InsertUserWithIdentityCommand struct {
	ID       string
	Email    string
	FullName string
	Identity Identity
}

// InsertWithIdentity creates a user without a password, signed in through identity.
func (r *Repository) InsertWithIdentity(ctx context.Context, arg InsertUserWithIdentityCommand) (*User, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	query := `
		INSERT INTO users (id, email, full_name)
		VALUES ($1, $2, $3)
		RETURNING id, email, full_name, password_hash, created_at, updated_at
	`

	rows, _ := tx.Query(ctx, query, arg.ID, arg.Email, arg.FullName)
	user, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[User])
	if err != nil {
		return nil, emailExistsOr(err)
	}

	if _, err := tx.Exec(ctx, insertIdentityQuery,
		string(arg.Identity.Provider), arg.Identity.Subject, user.ID,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &user, nil
}
