package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

// MeResult is GET /v1/me.
type MeResult struct {
	Auth   string
	Tenant Tenant
	User   *User
}

// GetTenant loads one tenant by id.
func (s *Store) GetTenant(ctx context.Context, id uuid.UUID) (Tenant, error) {
	var tenant Tenant
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, created_at, updated_at
		FROM tenants
		WHERE id = $1
	`, id).Scan(&tenant.ID, &tenant.Name, &tenant.CreatedAt, &tenant.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Tenant{}, ErrNotFound
		}
		return Tenant{}, fmt.Errorf("get tenant: %w", err)
	}
	return tenant, nil
}

// GetUserByID loads one user by id scoped to a tenant.
func (s *Store) GetUserByID(ctx context.Context, tenantID, userID uuid.UUID) (User, error) {
	user, err := scanUser(s.pool.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM users
		WHERE id = $1 AND tenant_id = $2
	`, userID, tenantID))
	if err != nil {
		return User{}, wrapErr("get user", err)
	}
	return user, nil
}

// Me returns the current principal's tenant and optional user.
func (s *Service) Me(ctx context.Context, principal auth.Principal) (MeResult, error) {
	tenant, err := s.store.GetTenant(ctx, principal.TenantID)
	if err != nil {
		return MeResult{}, err
	}
	out := MeResult{
		Auth:   string(principal.Kind),
		Tenant: tenant,
	}
	if principal.Kind == auth.KindSession && principal.UserID != nil {
		user, err := s.store.GetUserByID(ctx, principal.TenantID, *principal.UserID)
		if err != nil {
			return MeResult{}, err
		}
		out.User = &user
	}
	return out, nil
}

type meUserResponse struct {
	ID         uuid.UUID `json:"id"`
	Email      string    `json:"email"`
	Role       string    `json:"role"`
	IsOperator bool      `json:"is_operator"`
}

type meTenantResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type meResponse struct {
	Auth       string           `json:"auth"`
	IsOperator bool             `json:"is_operator"`
	Tenant     meTenantResponse `json:"tenant"`
	User       *meUserResponse  `json:"user"`
}

// Me handles GET /v1/me for either principal kind.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	out, err := h.svc.Me(r.Context(), principal)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	body := meResponse{
		Auth: out.Auth,
		Tenant: meTenantResponse{
			ID:        out.Tenant.ID,
			Name:      out.Tenant.Name,
			CreatedAt: out.Tenant.CreatedAt,
			UpdatedAt: out.Tenant.UpdatedAt,
		},
	}
	if out.User != nil {
		body.IsOperator = out.User.IsOperator
		body.User = &meUserResponse{
			ID:         out.User.ID,
			Email:      out.User.Email,
			Role:       out.User.Role,
			IsOperator: out.User.IsOperator,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, body)
}
