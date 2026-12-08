package account

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
)

const (
	sessionTokenBytes = 32
	sessionTTL        = 14 * 24 * time.Hour
)

// newSessionToken returns a base64url cookie value and the hex SHA-256 to store.
func newSessionToken() (plaintext, hash string, err error) {
	var buf [sessionTokenBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", "", fmt.Errorf("session token: %w", err)
	}
	plaintext = base64.RawURLEncoding.EncodeToString(buf[:])
	return plaintext, auth.HashSessionToken(plaintext), nil
}

func hashSessionToken(plaintext string) string {
	return auth.HashSessionToken(plaintext)
}

func sessionExpiry(now time.Time) time.Time {
	return now.Add(sessionTTL)
}
