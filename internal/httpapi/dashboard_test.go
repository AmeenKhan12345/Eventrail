package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/AmeenKhan12345/Eventrail/internal/secrets"
)

func testDashboardRouter(t *testing.T, fsys fstest.MapFS, cookieSecure bool) http.Handler {
	t.Helper()
	box, err := secrets.NewBox(make([]byte, 32))
	if err != nil {
		t.Fatalf("box: %v", err)
	}
	return NewRouter(Deps{
		Pool:           pool,
		OperatorAPIKey: operatorKey,
		Box:            box,
		CookieSecure:   cookieSecure,
		PublicOrigin:   "http://localhost:8080",
		DashboardFS:    fsys,
	})
}

func TestDashboardSPAAndAssets(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>Eventrail</title>")},
		"assets/app.js": {Data: []byte("console.log('ok')")},
	}
	h := testDashboardRouter(t, fsys, true)

	t.Run("spa path returns index.html", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/endpoints", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "<title>Eventrail</title>") {
			t.Fatalf("body = %q", body)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("cache = %q", rec.Header().Get("Cache-Control"))
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if csp == "" {
			t.Fatal("missing CSP")
		}
		if strings.Contains(csp, "script-src") && strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
			t.Fatalf("script-src must not allow unsafe-inline: %s", csp)
		}
		if !strings.Contains(csp, "script-src 'self'") {
			t.Fatalf("script-src missing self: %s", csp)
		}
		if strings.Contains(csp, "script-src") {
			// Ensure unsafe-inline is not attached to script-src specifically.
			for _, part := range strings.Split(csp, ";") {
				part = strings.TrimSpace(part)
				if strings.HasPrefix(part, "script-src") && strings.Contains(part, "unsafe-inline") {
					t.Fatalf("script-src has unsafe-inline: %s", part)
				}
			}
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("missing nosniff")
		}
		if rec.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("missing referrer-policy")
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Fatal("missing frame options")
		}
		if rec.Header().Get("Strict-Transport-Security") != "max-age=31536000" {
			t.Fatalf("HSTS = %q", rec.Header().Get("Strict-Transport-Security"))
		}
	})

	t.Run("asset returns bytes with immutable cache", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
		if rec.Body.String() != "console.log('ok')" {
			t.Fatalf("body = %q", rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatalf("cache = %q", rec.Header().Get("Cache-Control"))
		}
	})

	t.Run("unknown v1 path returns JSON 404", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/unknown", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("json: %v body %s", err, rec.Body.String())
		}
		if body.Error.Code != "not_found" {
			t.Fatalf("error = %+v", body.Error)
		}
		if strings.Contains(rec.Body.String(), "<!doctype") {
			t.Fatal("API 404 must not return index.html")
		}
		if rec.Header().Get("Content-Security-Policy") != "" {
			t.Fatal("API responses must not get dashboard CSP")
		}
	})
}

func TestDashboardMissingBuild(t *testing.T) {
	fsys := fstest.MapFS{
		".keep": {Data: []byte("placeholder")},
	}
	h := testDashboardRouter(t, fsys, false)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/overview", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "dashboard UI is not built") {
		t.Fatalf("body = %q", body)
	}
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("HSTS must be off when CookieSecure is false")
	}
}

func TestAPIResponsesUnaffectedByDashboardHeaders(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html": {Data: []byte("<html>ui</html>")},
	}
	h := testDashboardRouter(t, fsys, true)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Security-Policy") != "" {
		t.Fatal("healthz must not carry dashboard CSP")
	}
	if rec.Header().Get("X-Frame-Options") != "" {
		t.Fatal("healthz must not carry X-Frame-Options from dashboard")
	}
}
