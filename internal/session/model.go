package session

import "time"

// Session is a server-side login. The raw token lives only in the client's
// cookie; the DB stores its SHA-256 hash.
type Session struct {
	TokenHash []byte    `db:"token_hash"`
	UserID    string    `db:"user_id"`
	CreatedAt time.Time `db:"created_at"`
	ExpiresAt time.Time `db:"expires_at"`
}
