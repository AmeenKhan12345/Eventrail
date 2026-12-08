package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestCSRFMiddleware(t *testing.T) {
	tenantID := uuid.New()
	userID := uuid.New()
	withSession := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := withPrincipal(r.Context(), Principal{TenantID: tenantID, UserID: &userID, Kind: KindSession})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	withAPIKey := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := withPrincipal(r.Context(), Principal{TenantID: tenantID, Kind: KindAPIKey})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	const origin = "http://localhost:3000"

	t.Run("session post without header", func(t *testing.T) {
		h := withSession(CSRF(origin)(okHandler))
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d", rec.Code)
		}
	})
	t.Run("session post bad origin", func(t *testing.T) {
		h := withSession(CSRF(origin)(okHandler))
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set("X-Requested-With", "eventrail")
		req.Header.Set("Origin", "http://evil")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d", rec.Code)
		}
	})
	t.Run("session post ok", func(t *testing.T) {
		h := withSession(CSRF(origin)(okHandler))
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set("X-Requested-With", "eventrail")
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d", rec.Code)
		}
	})
	t.Run("api key post without header", func(t *testing.T) {
		h := withAPIKey(CSRF(origin)(okHandler))
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d", rec.Code)
		}
	})
	t.Run("session get without header", func(t *testing.T) {
		h := withSession(CSRF(origin)(okHandler))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d", rec.Code)
		}
	})
}

func TestSessionOnly(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	t.Run("rejects api key", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := withPrincipal(r.Context(), Principal{TenantID: uuid.New(), Kind: KindAPIKey})
			SessionOnly(okHandler).ServeHTTP(w, r.WithContext(ctx))
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d", rec.Code)
		}
	})
	t.Run("allows session", func(t *testing.T) {
		userID := uuid.New()
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := withPrincipal(r.Context(), Principal{TenantID: uuid.New(), UserID: &userID, Kind: KindSession})
			SessionOnly(okHandler).ServeHTTP(w, r.WithContext(ctx))
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d", rec.Code)
		}
	})
}
