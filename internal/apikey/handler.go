package apikey

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

const maxBodyBytes = 1 << 20
const keyWarning = "This key will not be shown again."

// service is what the handler needs. *Service satisfies it.
type service interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]Key, error)
	Create(ctx context.Context, tenantID uuid.UUID, createdBy uuid.UUID, name string) (CreateResult, error)
	Revoke(ctx context.Context, tenantID, id uuid.UUID) error
}

// Handler serves API key management routes. Mount behind Tenant + SessionOnly.
type Handler struct {
	svc service
}

// NewHandler returns a handler that calls the given service.
func NewHandler(svc service) *Handler {
	return &Handler{svc: svc}
}

// Routes returns the API key routes.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Delete("/{id}", h.revoke)
	return r
}

type keyResponse struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	KeyPrefix string     `json:"key_prefix"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}

type listResponse struct {
	Data []keyResponse `json:"data"`
}

type createRequest struct {
	Name string `json:"name"`
}

type createResponse struct {
	keyResponse
	APIKey  string `json:"api_key"`
	Warning string `json:"warning"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := auth.TenantID(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	keys, err := h.svc.List(r.Context(), tenantID)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	data := make([]keyResponse, 0, len(keys))
	for _, key := range keys {
		data = append(data, toResponse(key))
	}
	httpx.WriteJSON(w, http.StatusOK, listResponse{Data: data})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := auth.TenantID(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	principal, ok := auth.PrincipalFrom(r.Context())
	if !ok || principal.UserID == nil {
		httpx.WriteError(w, http.StatusForbidden, "forbidden", "this action requires a signed-in user")
		return
	}
	var req createRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	out, err := h.svc.Create(r.Context(), tenantID, *principal.UserID, req.Name)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, createResponse{
		keyResponse: toResponse(out.Key),
		APIKey:      out.Plaintext,
		Warning:     keyWarning,
	})
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := auth.TenantID(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid id")
		return
	}
	if err := h.svc.Revoke(r.Context(), tenantID, id); err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrInvalidInput) {
		message := err.Error()
		var invalid *ValidationError
		if errors.As(err, &invalid) {
			message = invalid.Message
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "api key not found")
		return
	}
	slog.Error("api key request", "err", err, "method", r.Method, "path", r.URL.Path)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}

func toResponse(key Key) keyResponse {
	return keyResponse{
		ID:        key.ID,
		Name:      key.Name,
		KeyPrefix: key.Prefix,
		CreatedAt: key.CreatedAt,
		RevokedAt: key.RevokedAt,
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dest)
}
