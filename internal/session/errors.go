package session

import "errors"

// ErrSessionNotFound covers unknown, expired and revoked sessions alike.
var ErrSessionNotFound = errors.New("session not found")
