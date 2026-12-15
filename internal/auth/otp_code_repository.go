package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OTPCodeRepository struct {
	db *pgxpool.Pool
}

func NewOTPCodeRepository(db *pgxpool.Pool) *OTPCodeRepository {
	return &OTPCodeRepository{db: db}
}

type InsertOTPCodeCommand struct {
	Ticket    string
	Recipient string
	Purpose   OTPCodePurpose
	Code      string
	ExpiresAt time.Time
}

func (r *OTPCodeRepository) Insert(ctx context.Context, arg InsertOTPCodeCommand) error {
	query := `
		INSERT INTO otp_codes (ticket, recipient, purpose, code, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`

	_, err := r.db.Exec(ctx, query, arg.Ticket, arg.Recipient, string(arg.Purpose), arg.Code, arg.ExpiresAt)
	return err
}

// Replace gives a ticket a fresh code and resets its attempts, even if the old code expired.
func (r *OTPCodeRepository) Replace(ctx context.Context, arg InsertOTPCodeCommand) (replaced bool, err error) {
	query := `
		UPDATE otp_codes
		SET code = $4,
		    attempts = 0,
		    expires_at = $5,
		    created_at = now()
		WHERE ticket = $1
		  AND recipient = $2
		  AND purpose = $3
	`

	tag, err := r.db.Exec(ctx, query, arg.Ticket, arg.Recipient, string(arg.Purpose), arg.Code, arg.ExpiresAt)
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() == 1, nil
}

func (r *OTPCodeRepository) DeleteByRecipient(ctx context.Context, recipient string, purpose OTPCodePurpose) error {
	query := `
		DELETE FROM otp_codes
		WHERE recipient = $1 AND purpose = $2
	`

	_, err := r.db.Exec(ctx, query, recipient, string(purpose))
	return err
}

// IncrementAttempts counts one attempt on a usable code and returns the row
// after counting. The row lock makes concurrent attempts count one by one.
func (r *OTPCodeRepository) IncrementAttempts(
	ctx context.Context,
	ticket string,
	recipient string,
	purpose OTPCodePurpose,
	maxAttempts int,
	now time.Time,
) (c OTPCode, counted bool, err error) {
	query := `
		UPDATE otp_codes
		SET attempts = attempts + 1
		WHERE ticket = $1
		  AND recipient = $2
		  AND purpose = $3
		  AND attempts < $4
		  AND expires_at > $5
		RETURNING ticket, recipient, purpose, code, attempts, expires_at
	`

	c, err = scanOTPCode(r.db.QueryRow(ctx, query, ticket, recipient, string(purpose), maxAttempts, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return OTPCode{}, false, nil
	}
	if err != nil {
		return OTPCode{}, false, err
	}

	return c, true, nil
}

func (r *OTPCodeRepository) Find(
	ctx context.Context,
	ticket string,
	recipient string,
	purpose OTPCodePurpose,
) (OTPCode, error) {
	query := `
		SELECT ticket, recipient, purpose, code, attempts, expires_at
		FROM otp_codes
		WHERE ticket = $1 AND recipient = $2 AND purpose = $3
	`

	c, err := scanOTPCode(r.db.QueryRow(ctx, query, ticket, recipient, string(purpose)))
	if errors.Is(err, pgx.ErrNoRows) {
		return OTPCode{}, ErrOTPCodeNotFound
	}

	return c, err
}

func scanOTPCode(row pgx.Row) (OTPCode, error) {
	var c OTPCode
	var purpose string
	err := row.Scan(&c.Ticket, &c.Recipient, &purpose, &c.Code, &c.Attempts, &c.ExpiresAt)
	c.Purpose = OTPCodePurpose(purpose)
	return c, err
}
