package auth

import (
	"net/http"

	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

const csrfHeader = "X-Requested-With"
const csrfHeaderValue = "eventrail"

// CSRF protects cookie-authenticated state-changing requests.
// Bearer API key principals are exempt. GET/HEAD/OPTIONS are exempt.
// When Kind is session and the method is POST/PUT/PATCH/DELETE, the request
// must send X-Requested-With: eventrail. If Origin is present it must equal
// publicOrigin.
func CSRF(publicOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFrom(r.Context())
			if !ok || principal.Kind != KindSession || !csrfMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			if r.Header.Get(csrfHeader) != csrfHeaderValue {
				httpx.WriteError(w, http.StatusForbidden, "forbidden", "csrf check failed")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" && origin != publicOrigin {
				httpx.WriteError(w, http.StatusForbidden, "forbidden", "csrf check failed")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func csrfMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
