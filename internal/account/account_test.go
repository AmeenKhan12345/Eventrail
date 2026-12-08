package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
	"github.com/AmeenKhan12345/Eventrail/internal/platform/postgres"
)

var (
	testStore *Store
	pool      *pgxpool.Pool
)

func TestMain(m *testing.M) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("TEST_DATABASE_URL is required")
	}
	root, err := moduleRoot()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		log.Fatal(err)
	}
	if err := os.Setenv("RUN_MIGRATIONS", "true"); err != nil {
		log.Fatal(err)
	}
	if err := postgres.RunMigrations(databaseURL); err != nil {
		log.Fatal(err)
	}
	pool, err = postgres.NewPool(context.Background(), databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	testStore = NewStore(pool)
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func TestSignupAtomicAndDuplicateEmail(t *testing.T) {
	truncate(t)
	svc := NewService(testStore, nil)

	before, err := testStore.CountTenants(context.Background())
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	out, err := svc.Signup(context.Background(), "Owner@Example.com", "password123", " Acme ", "ua", "127.0.0.1")
	if err != nil {
		t.Fatalf("Signup: %v", err)
	}
	if out.User.Email != "owner@example.com" || out.User.Role != "owner" || out.Tenant.Name != "Acme" || out.Token == "" {
		t.Fatalf("out = %+v", out)
	}
	after, err := testStore.CountTenants(context.Background())
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if after != before+1 {
		t.Fatalf("tenants before=%d after=%d", before, after)
	}

	_, err = svc.Signup(context.Background(), "OWNER@example.com", "password123", "Other", "ua", "127.0.0.1")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("dup err = %v", err)
	}
	final, err := testStore.CountTenants(context.Background())
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if final != after {
		t.Fatalf("duplicate signup left a tenant: before dup %d after %d", after, final)
	}
}

func TestLoginSuccessCookie(t *testing.T) {
	truncate(t)
	limiter := NewLimiter()
	t.Cleanup(limiter.Stop)
	svc := NewService(testStore, limiter)
	handler := NewHandler(svc, true)
	router := chi.NewRouter()
	router.Mount("/v1/auth", handler.Routes())

	mustSignup(t, svc, "login@example.com", "password123", "Co")

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"login@example.com","password":"password123"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	cookie := firstCookie(t, rec, auth.SessionCookieName)
	if !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode || !cookie.Secure {
		t.Fatalf("cookie = %+v", cookie)
	}
	if cookie.MaxAge != int(sessionTTL.Seconds()) || cookie.Value == "" {
		t.Fatalf("cookie maxage/value = %+v", cookie)
	}
}

func TestLoginFailuresIdentical(t *testing.T) {
	truncate(t)
	svc := NewService(testStore, nil)
	handler := NewHandler(svc, false)
	router := chi.NewRouter()
	router.Mount("/v1/auth", handler.Routes())
	mustSignup(t, svc, "known@example.com", "password123", "Co")

	unknown := postAuth(t, router, "/v1/auth/login", `{"email":"missing@example.com","password":"password123"}`)
	wrong := postAuth(t, router, "/v1/auth/login", `{"email":"known@example.com","password":"bad-password"}`)
	if unknown.status != http.StatusUnauthorized || wrong.status != http.StatusUnauthorized {
		t.Fatalf("status unknown=%d wrong=%d", unknown.status, wrong.status)
	}
	if unknown.body != wrong.body {
		t.Fatalf("bodies differ:\n%s\n%s", unknown.body, wrong.body)
	}

	disableUser(t, "known@example.com")
	disabled := postAuth(t, router, "/v1/auth/login", `{"email":"known@example.com","password":"password123"}`)
	if disabled.status != http.StatusUnauthorized || disabled.body != unknown.body {
		t.Fatalf("disabled status=%d body=%s", disabled.status, disabled.body)
	}
}

func TestExpiredSessionRejected(t *testing.T) {
	truncate(t)
	svc := NewService(testStore, nil)
	out := mustSignup(t, svc, "sess@example.com", "password123", "Co")

	hash := hashSessionToken(out.Token)
	_, err := pool.Exec(context.Background(), `
		UPDATE sessions SET expires_at = now() - interval '1 minute' WHERE token_hash = $1
	`, hash)
	if err != nil {
		t.Fatalf("expire: %v", err)
	}
	_, err = svc.LookupSession(context.Background(), out.Token)
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v", err)
	}
}

func TestLogoutDeletesSession(t *testing.T) {
	truncate(t)
	svc := NewService(testStore, nil)
	handler := NewHandler(svc, false)
	router := chi.NewRouter()
	router.Mount("/v1/auth", handler.Routes())
	out := mustSignup(t, svc, "out@example.com", "password123", "Co")

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: out.Token})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	_, err := svc.LookupSession(context.Background(), out.Token)
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("lookup after logout: %v", err)
	}
	cleared := firstCookie(t, rec, auth.SessionCookieName)
	if cleared.MaxAge >= 0 && cleared.Value != "" {
		t.Fatalf("cookie not cleared: %+v", cleared)
	}
}

func TestRateLimitTriggersAndRecovers(t *testing.T) {
	truncate(t)
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	limiter := NewLimiterWithClock(func() time.Time { return now })
	t.Cleanup(limiter.Stop)
	// Seed the user without burning limiter budget on signup.
	seedOwner(t, "rate@example.com", "password123", "Co")
	svc := NewService(testStore, limiter)
	handler := NewHandler(svc, false)
	router := chi.NewRouter()
	router.Mount("/v1/auth", handler.Routes())

	for i := 0; i < rateLimitAttempts; i++ {
		last := postAuth(t, router, "/v1/auth/login", `{"email":"rate@example.com","password":"wrong-password"}`)
		if last.status != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d body %s", i, last.status, last.body)
		}
	}
	blocked := postAuth(t, router, "/v1/auth/login", `{"email":"rate@example.com","password":"wrong-password"}`)
	if blocked.status != http.StatusTooManyRequests {
		t.Fatalf("blocked status = %d body %s", blocked.status, blocked.body)
	}
	if blocked.retryAfter == "" {
		t.Fatal("missing Retry-After")
	}

	now = now.Add(rateLimitWindow + time.Second)
	recovered := postAuth(t, router, "/v1/auth/login", `{"email":"rate@example.com","password":"password123"}`)
	if recovered.status != http.StatusOK {
		t.Fatalf("recovered status = %d body %s", recovered.status, recovered.body)
	}
}

func TestValidationFailures(t *testing.T) {
	truncate(t)
	svc := NewService(testStore, nil)
	handler := NewHandler(svc, false)
	router := chi.NewRouter()
	router.Mount("/v1/auth", handler.Routes())

	tests := []struct {
		name string
		path string
		body string
	}{
		{name: "bad email", path: "/v1/auth/signup", body: `{"email":"not-an-email","password":"password123","tenant_name":"Co"}`},
		{name: "short password", path: "/v1/auth/signup", body: `{"email":"a@example.com","password":"short","tenant_name":"Co"}`},
		{name: "missing tenant", path: "/v1/auth/signup", body: `{"email":"a@example.com","password":"password123","tenant_name":""}`},
		{name: "login bad email", path: "/v1/auth/login", body: `{"email":"bad","password":"password123"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := postAuth(t, router, tt.path, tt.body)
			if res.status != http.StatusBadRequest {
				t.Fatalf("status = %d body %s", res.status, res.body)
			}
			var payload httpx.ErrorBody
			if err := json.Unmarshal([]byte(res.body), &payload); err != nil {
				t.Fatalf("json: %v", err)
			}
			if payload.Error.Code != "invalid_input" {
				t.Fatalf("code = %s", payload.Error.Code)
			}
		})
	}
}

type authHTTPResult struct {
	status     int
	body       string
	retryAfter string
	header     http.Header
}

func postAuth(t *testing.T, router http.Handler, path, body string) authHTTPResult {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.0.2.10:9999"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return authHTTPResult{
		status:     rec.Code,
		body:       rec.Body.String(),
		retryAfter: rec.Header().Get("Retry-After"),
		header:     rec.Header().Clone(),
	}
}

func mustSignup(t *testing.T, svc *Service, email, password, tenant string) SignupResult {
	t.Helper()
	out, err := svc.Signup(context.Background(), email, password, tenant, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("Signup: %v", err)
	}
	return out
}

func seedOwner(t *testing.T, email, password, tenantName string) {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	_, _, err = testStore.CreateOwnerWithTenant(context.Background(), tenantName, strings.ToLower(email), hash)
	if err != nil {
		t.Fatalf("seed owner: %v", err)
	}
}

func disableUser(t *testing.T, email string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		UPDATE users SET disabled_at = now() WHERE email = $1
	`, strings.ToLower(email))
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
}

func firstCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	result := rec.Result()
	defer result.Body.Close()
	for _, c := range result.Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("cookie %s missing; set-cookie=%v", name, rec.Header().Values("Set-Cookie"))
	return nil
}

func truncate(t *testing.T) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}
