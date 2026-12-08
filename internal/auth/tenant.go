package auth

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"net/http"

	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

// keyLookup is the API-key read the middleware needs.
type keyLookup interface {
	GetByPrefix(ctx context.Context, prefix string) (Key, error)
}

// sessionLookup loads a principal from a hashed session cookie.
type sessionLookup interface {
	GetSessionUser(ctx context.Context, tokenHash string) (SessionUser, error)
}

type tenantIDKey struct{}

// TenantID returns the tenant id stored by the Tenant middleware.
func TenantID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(tenantIDKey{}).(uuid.UUID)
	return id, ok
}

// Tenant authenticates either a Bearer API key or the session cookie.
// If Authorization is present, only the API key path runs (no cookie fallback).
// Every failure writes the same 401. Keys and cookies are never logged.
func Tenant(keys keyLookup, sessions sessionLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				principal, ok := authenticateAPIKey(r.Context(), keys, r.Header.Get("Authorization"))
				if !ok {
					unauthorized(w)
					return
				}
				next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), principal)))
				return
			}

			principal, ok := authenticateSession(r.Context(), sessions, r)
			if !ok {
				unauthorized(w)
				return
			}
			next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), principal)))
		})
	}
}

func authenticateAPIKey(ctx context.Context, keys keyLookup, header string) (Principal, bool) {
	plaintext := bearerToken(header)
	prefix, err := Parse(plaintext)
	if err != nil {
		return Principal{}, false
	}
	record, err := keys.GetByPrefix(ctx, prefix)
	if err != nil || record.Revoked || !sameHash(record.Hash, plaintext) {
		return Principal{}, false
	}
	return Principal{TenantID: record.TenantID, Kind: KindAPIKey}, true
}

func authenticateSession(ctx context.Context, sessions sessionLookup, r *http.Request) (Principal, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return Principal{}, false
	}
	user, err := sessions.GetSessionUser(ctx, HashSessionToken(c.Value))
	if err != nil {
		return Principal{}, false
	}
	userID := user.UserID
	return Principal{TenantID: user.TenantID, UserID: &userID, Kind: KindSession}, true
}

func unauthorized(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
}

func sameHash(storedHex, plaintext string) bool {
	stored, err := hex.DecodeString(storedHex)
	got, err2 := hex.DecodeString(Hash(plaintext))
	if err != nil || err2 != nil || len(stored) == 0 || len(got) != len(stored) {
		return false
	}
	return subtle.ConstantTimeCompare(got, stored) == 1
}
