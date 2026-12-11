package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestOperatorAccessSessionAndKey(t *testing.T) {
	truncate(t)
	session := signupSession(t, "ops@example.com", "password123", "OpsCo")
	tenant := createTenant(t, "KeyTenant")

	t.Run("non-operator session gets 403", func(t *testing.T) {
		rec := doCookie(t, http.MethodGet, "/v1/operator/stats/queue", session.cookie, "", "", "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("me reports is_operator false", func(t *testing.T) {
		rec := doCookie(t, http.MethodGet, "/v1/me", session.cookie, "", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
		var body struct {
			IsOperator bool `json:"is_operator"`
			User       *struct {
				IsOperator bool `json:"is_operator"`
			} `json:"user"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("json: %v", err)
		}
		if body.IsOperator || body.User == nil || body.User.IsOperator {
			t.Fatalf("me = %+v", body)
		}
	})

	promoteOperator(t, "ops@example.com")

	t.Run("operator session gets 200", func(t *testing.T) {
		rec := doCookie(t, http.MethodGet, "/v1/operator/stats/queue", session.cookie, "", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("me reports is_operator true", func(t *testing.T) {
		rec := doCookie(t, http.MethodGet, "/v1/me", session.cookie, "", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
		var body struct {
			IsOperator bool `json:"is_operator"`
			User       *struct {
				IsOperator bool `json:"is_operator"`
			} `json:"user"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("json: %v", err)
		}
		if !body.IsOperator || body.User == nil || !body.User.IsOperator {
			t.Fatalf("me = %+v", body)
		}
	})

	t.Run("env operator key still works", func(t *testing.T) {
		rec := do(t, http.MethodGet, "/v1/operator/stats/queue", operatorKey, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("tenant api key gets 403", func(t *testing.T) {
		rec := do(t, http.MethodGet, "/v1/operator/stats/queue", tenant.APIKey, "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("api key me has is_operator false", func(t *testing.T) {
		rec := do(t, http.MethodGet, "/v1/me", tenant.APIKey, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
		var body struct {
			IsOperator bool            `json:"is_operator"`
			User       json.RawMessage `json:"user"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("json: %v", err)
		}
		if body.IsOperator || string(body.User) != "null" {
			t.Fatalf("me = %+v", body)
		}
	})

	t.Run("unauthenticated gets 401", func(t *testing.T) {
		rec := do(t, http.MethodGet, "/v1/operator/stats/queue", "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("csrf enforced for operator session mutations", func(t *testing.T) {
		body := `{"name":"FromSessionOps"}`
		noCSRF := doCookie(t, http.MethodPost, "/v1/tenants", session.cookie, body, "", "")
		if noCSRF.Code != http.StatusForbidden {
			t.Fatalf("no csrf status = %d body %s", noCSRF.Code, noCSRF.Body.String())
		}
		ok := doCookie(t, http.MethodPost, "/v1/tenants", session.cookie, body, "eventrail", publicOrigin)
		if ok.Code != http.StatusCreated {
			t.Fatalf("with csrf status = %d body %s", ok.Code, ok.Body.String())
		}
	})

	demoteOperator(t, "ops@example.com")

	t.Run("demote removes access on next request with same cookie", func(t *testing.T) {
		rec := doCookie(t, http.MethodGet, "/v1/operator/stats/queue", session.cookie, "", "", "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
	})
}

func promoteOperator(t *testing.T, email string) {
	t.Helper()
	tag, err := pool.Exec(context.Background(), `
		UPDATE users SET is_operator = true, updated_at = now() WHERE email = $1
	`, strings.ToLower(email))
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("promote rows = %d", tag.RowsAffected())
	}
}

func demoteOperator(t *testing.T, email string) {
	t.Helper()
	tag, err := pool.Exec(context.Background(), `
		UPDATE users SET is_operator = false, updated_at = now() WHERE email = $1
	`, strings.ToLower(email))
	if err != nil {
		t.Fatalf("demote: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("demote rows = %d", tag.RowsAffected())
	}
}

func TestMeSessionIncludesIsOperator(t *testing.T) {
	truncate(t)
	session := signupSession(t, "me-op@example.com", "password123", "MeOp")
	promoteOperator(t, "me-op@example.com")

	rec := doCookie(t, http.MethodGet, "/v1/me", session.cookie, "", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Auth       string `json:"auth"`
		IsOperator bool   `json:"is_operator"`
		User       *struct {
			Email      string `json:"email"`
			IsOperator bool   `json:"is_operator"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body.Auth != "session" || !body.IsOperator || body.User == nil || !body.User.IsOperator {
		t.Fatalf("me = %+v", body)
	}
}
