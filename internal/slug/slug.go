package slug

import (
	"crypto/rand"
	"strings"
)

const defaultLength = 7

// base36Alphabet holds lowercase letters and digits only,
// since slugs are case-insensitive.
const base36Alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// maxUnbiasedByte is the largest multiple of len(base36Alphabet) that fits in a byte.
// Bytes at or above it are rejected to avoid modulo bias.
const maxUnbiasedByte = 256 - 256%len(base36Alphabet) // 252

// Generate returns a random base36 slug of defaultLength characters.
func Generate() string {
	buf := make([]byte, defaultLength)

	var sb strings.Builder
	sb.Grow(defaultLength)
	for sb.Len() < defaultLength {
		// crypto/rand.Read never returns an error (Go 1.24+).
		_, _ = rand.Read(buf)
		for _, b := range buf {
			if int(b) >= maxUnbiasedByte {
				continue
			}
			sb.WriteByte(base36Alphabet[int(b)%len(base36Alphabet)])
			if sb.Len() == defaultLength {
				break
			}
		}
	}

	return sb.String()
}

// IsValid reports whether s is a valid slug: a non-empty ASCII string of [A-Za-z0-9-_].
func IsValid(s string) bool {
	if len(s) == 0 {
		return false
	}

	for i := 0; i < len(s); i++ {
		if !isAllowedByte(s[i]) {
			return false
		}
	}

	return true
}

func isAllowedByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z':
		return true
	case b >= 'A' && b <= 'Z':
		return true
	case b >= '0' && b <= '9':
		return true
	case b == '-' || b == '_':
		return true
	default:
		return false
	}
}
