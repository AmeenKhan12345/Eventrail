package auth

import (
	"net/http"

	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

// SessionOnly rejects API key principals. Use on routes that need a signed-in user.
func SessionOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFrom(r.Context())
		if !ok || principal.Kind != KindSession || principal.UserID == nil {
			httpx.WriteError(w, http.StatusForbidden, "forbidden", "this action requires a signed-in user")
			return
		}
		next.ServeHTTP(w, r)
	})
}
