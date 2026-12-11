package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"

	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

// operatorFlag reads users.is_operator. Implementations must hit the database
// (or equivalent source of truth) on every call — never a value cached on the
// session row or cookie.
type operatorFlag interface {
	UserIsOperator(ctx context.Context, userID uuid.UUID) (bool, error)
}

// OperatorAccess allows either the env OPERATOR_API_KEY as a Bearer token, or a
// signed-in session whose user currently has is_operator = true.
//
// Unauthenticated requests get 401. Authenticated non-operators (tenant API key
// or non-operator session) get 403. When a session is accepted, the principal is
// attached so CSRF can protect mutating methods.
func OperatorAccess(envKey string, sessions sessionLookup, keys keyLookup, flags operatorFlag) func(http.Handler) http.Handler {
	expected := sha256.Sum256([]byte(envKey))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				sum := sha256.Sum256([]byte(bearerToken(r.Header.Get("Authorization"))))
				if subtle.ConstantTimeCompare(expected[:], sum[:]) == 1 {
					next.ServeHTTP(w, r)
					return
				}
				if _, ok := authenticateAPIKey(r.Context(), keys, r.Header.Get("Authorization")); ok {
					httpx.WriteError(w, http.StatusForbidden, "forbidden", "forbidden")
					return
				}
				unauthorized(w)
				return
			}

			principal, ok := authenticateSession(r.Context(), sessions, r)
			if !ok || principal.UserID == nil {
				unauthorized(w)
				return
			}
			// Fresh DB read — do not trust a flag stashed on the session cookie.
			isOperator, err := flags.UserIsOperator(r.Context(), *principal.UserID)
			if err != nil {
				unauthorized(w)
				return
			}
			if !isOperator {
				httpx.WriteError(w, http.StatusForbidden, "forbidden", "forbidden")
				return
			}
			next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), principal)))
		})
	}
}
