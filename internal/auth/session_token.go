package auth

import (
	"crypto/sha256"
	"encoding/hex"
)

// SessionCookieName is the browser cookie that carries a login session.
const SessionCookieName = "eventrail_session"

// HashSessionToken returns the hex SHA-256 digest stored for a session cookie value.
func HashSessionToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}
