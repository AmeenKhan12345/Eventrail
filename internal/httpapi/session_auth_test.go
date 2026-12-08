package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
)

// Unique RemoteAddr per signup so the shared package handler's IP rate
// limiter does not trip across tests in this package.
var signupIPSeq atomic.Uint64

const publicOrigin = "http://localhost:3000"

func TestSessionAndAPIKeyBothAuthenticateEndpoints(t *testing.T) {
	truncate(t)
	session := signupSession(t, "owner@example.com", "password123", "Acme")
	tenant := createTenant(t, "KeyCo")

	rec := doCookie(t, http.MethodGet, "/v1/endpoints", session.cookie, "", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("session get status = %d body %s", rec.Code, rec.Body.String())
	}
	rec = do(t, http.MethodGet, "/v1/endpoints", tenant.APIKey, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("api key get status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestInvalidAuthorizationIgnoresValidCookie(t *testing.T) {
	truncate(t)
	session := signupSession(t, "owner@example.com", "password123", "Acme")
	unknown, _, _, err := auth.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/endpoints", nil)
	req.Header.Set("Authorization", "Bearer "+unknown)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: session.cookie})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestCSRFForSessionAndBearer(t *testing.T) {
	truncate(t)
	session := signupSession(t, "owner@example.com", "password123", "Acme")
	tenant := createTenant(t, "KeyCo")
	body := `{"url":"https://example.com/hook","description":"x"}`

	noHeader := doCookie(t, http.MethodPost, "/v1/endpoints", session.cookie, body, "", "")
	if noHeader.Code != http.StatusForbidden {
		t.Fatalf("no csrf header status = %d body %s", noHeader.Code, noHeader.Body.String())
	}

	badOrigin := doCookie(t, http.MethodPost, "/v1/endpoints", session.cookie, body, "eventrail", "http://evil.example")
	if badOrigin.Code != http.StatusForbidden {
		t.Fatalf("bad origin status = %d body %s", badOrigin.Code, badOrigin.Body.String())
	}

	ok := doCookie(t, http.MethodPost, "/v1/endpoints", session.cookie, body, "eventrail", publicOrigin)
	if ok.Code != http.StatusCreated {
		t.Fatalf("csrf ok status = %d body %s", ok.Code, ok.Body.String())
	}

	bearer := do(t, http.MethodPost, "/v1/endpoints", tenant.APIKey, body)
	if bearer.Code != http.StatusCreated {
		t.Fatalf("bearer without csrf status = %d body %s", bearer.Code, bearer.Body.String())
	}
}

func TestAPIKeyManagementSessionOnly(t *testing.T) {
	truncate(t)
	session := signupSession(t, "owner@example.com", "password123", "Acme")
	tenant := createTenant(t, "KeyCo")

	denied := do(t, http.MethodGet, "/v1/api-keys", tenant.APIKey, "")
	if denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), "signed-in user") {
		t.Fatalf("api key principal status = %d body %s", denied.Code, denied.Body.String())
	}

	created := doCookie(t, http.MethodPost, "/v1/api-keys", session.cookie, `{"name":"ci"}`, "eventrail", publicOrigin)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d body %s", created.Code, created.Body.String())
	}
	var createdBody struct {
		ID        string  `json:"id"`
		Name      string  `json:"name"`
		KeyPrefix string  `json:"key_prefix"`
		APIKey    string  `json:"api_key"`
		Warning   string  `json:"warning"`
		RevokedAt *string `json:"revoked_at"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if createdBody.APIKey == "" || createdBody.Warning == "" || createdBody.Name != "ci" {
		t.Fatalf("create body = %+v", createdBody)
	}
	plaintext := createdBody.APIKey

	listed := doCookie(t, http.MethodGet, "/v1/api-keys", session.cookie, "", "", "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list status = %d body %s", listed.Code, listed.Body.String())
	}
	if strings.Contains(listed.Body.String(), plaintext) || strings.Contains(listed.Body.String(), `"api_key"`) {
		t.Fatalf("list leaked plaintext: %s", listed.Body.String())
	}

	ok := do(t, http.MethodGet, "/v1/endpoints", plaintext, "")
	if ok.Code != http.StatusOK {
		t.Fatalf("new key auth status = %d", ok.Code)
	}

	revoked := doCookie(t, http.MethodDelete, "/v1/api-keys/"+createdBody.ID, session.cookie, "", "eventrail", publicOrigin)
	if revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke status = %d body %s", revoked.Code, revoked.Body.String())
	}
	stopped := do(t, http.MethodGet, "/v1/endpoints", plaintext, "")
	if stopped.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key status = %d", stopped.Code)
	}
}

func TestAPIKeyTenantIsolation(t *testing.T) {
	truncate(t)
	a := signupSession(t, "a@example.com", "password123", "A")
	b := signupSession(t, "b@example.com", "password123", "B")

	created := doCookie(t, http.MethodPost, "/v1/api-keys", a.cookie, `{"name":"a-key"}`, "eventrail", publicOrigin)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d body %s", created.Code, created.Body.String())
	}
	var createdBody struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatalf("decode: %v", err)
	}

	listB := doCookie(t, http.MethodGet, "/v1/api-keys", b.cookie, "", "", "")
	if listB.Code != http.StatusOK {
		t.Fatalf("list B status = %d", listB.Code)
	}
	if strings.Contains(listB.Body.String(), createdBody.ID) {
		t.Fatalf("B listed A's key: %s", listB.Body.String())
	}
	revokeB := doCookie(t, http.MethodDelete, "/v1/api-keys/"+createdBody.ID, b.cookie, "", "eventrail", publicOrigin)
	if revokeB.Code != http.StatusNotFound {
		t.Fatalf("revoke cross-tenant status = %d body %s", revokeB.Code, revokeB.Body.String())
	}
}

func TestMeForBothPrincipals(t *testing.T) {
	truncate(t)
	session := signupSession(t, "me@example.com", "password123", "MeCo")
	tenant := createTenant(t, "KeyCo")

	sessionMe := doCookie(t, http.MethodGet, "/v1/me", session.cookie, "", "", "")
	if sessionMe.Code != http.StatusOK {
		t.Fatalf("session me status = %d body %s", sessionMe.Code, sessionMe.Body.String())
	}
	var sessionBody struct {
		Auth string `json:"auth"`
		User *struct {
			Email string `json:"email"`
			Role  string `json:"role"`
		} `json:"user"`
		Tenant struct {
			Name string `json:"name"`
		} `json:"tenant"`
	}
	if err := json.Unmarshal(sessionMe.Body.Bytes(), &sessionBody); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if sessionBody.Auth != "session" || sessionBody.User == nil || sessionBody.User.Email != "me@example.com" || sessionBody.Tenant.Name != "MeCo" {
		t.Fatalf("session me = %+v", sessionBody)
	}

	keyMe := do(t, http.MethodGet, "/v1/me", tenant.APIKey, "")
	if keyMe.Code != http.StatusOK {
		t.Fatalf("key me status = %d body %s", keyMe.Code, keyMe.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(keyMe.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	if string(raw["auth"]) != `"api_key"` {
		t.Fatalf("auth = %s", raw["auth"])
	}
	if string(raw["user"]) != "null" {
		t.Fatalf("user = %s", raw["user"])
	}
	var keyTenant struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw["tenant"], &keyTenant); err != nil {
		t.Fatalf("tenant: %v", err)
	}
	if keyTenant.Name != "KeyCo" {
		t.Fatalf("tenant name = %q", keyTenant.Name)
	}
}

type sessionAuth struct {
	cookie string
}

func signupSession(t *testing.T, email, password, tenantName string) sessionAuth {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"email":       email,
		"password":    password,
		"tenant_name": tenantName,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signup", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = fmt.Sprintf("203.0.113.%d:1", signupIPSeq.Add(1)%250+1)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup status = %d body %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookieName && c.Value != "" {
			return sessionAuth{cookie: c.Value}
		}
	}
	t.Fatal("missing session cookie")
	return sessionAuth{}
}

func doCookie(t *testing.T, method, path, cookie, body, csrf, origin string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: cookie})
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-Requested-With", csrf)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
