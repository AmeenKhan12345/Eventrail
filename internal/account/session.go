package account

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"
)

const (
	sessionTokenBytes = 32
	sessionTTL        = 14 * 24 * time.Hour
	sessionCookieName = "eventrail_session"
)

// newSessionToken returns a base64url cookie value and the hex SHA-256 to store.
func newSessionToken() (plaintext, hash string, err error) {
	var buf [sessionTokenBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", "", fmt.Errorf("session token: %w", err)
	}
	plaintext = base64.RawURLEncoding.EncodeToString(buf[:])
	sum := sha256.Sum256([]byte(plaintext))
	return plaintext, hex.EncodeToString(sum[:]), nil
}

func hashSessionToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

func sessionExpiry(now time.Time) time.Time {
	return now.Add(sessionTTL)
}
