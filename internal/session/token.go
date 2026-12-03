package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const tokenSize = 32

// newToken returns a random cookie-safe token.
func newToken() string {
	b := make([]byte, tokenSize)
	_, _ = rand.Read(b) // never fails since Go 1.24
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashToken hashes the encoded token as-is, so a malformed cookie simply
// matches no row.
func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
