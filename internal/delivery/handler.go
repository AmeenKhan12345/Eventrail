package delivery

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

// service is what the handler needs. *Service satisfies it.
type service interface {
	Cancel(ctx context.Context, tenantID, id uuid.UUID) error
	Replay(ctx context.Context, tenantID, id uuid.UUID) error
}

// Handler serves delivery cancel and replay routes.
type Handler struct {
	svc service
}

// NewHandler returns a handler that calls the given service.
func NewHandler(svc service) *Handler {
	return &Handler{svc: svc}
}

// Routes returns the delivery routes. Mount them behind auth.Tenant.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/{id}/cancel", h.cancel)
	r.Post("/{id}/replay", h.replay)
	return r
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Cancel(r.Context(), tenantID, id); err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) replay(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Replay(r.Context(), tenantID, id); err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func tenantID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := auth.TenantID(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return uuid.UUID{}, false
	}
	return id, true
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid id")
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "delivery not found")
		return
	}
	if errors.Is(err, ErrConflict) {
		message := err.Error()
		var conflict *ConflictError
		if errors.As(err, &conflict) {
			message = conflict.Message
		}
		httpx.WriteError(w, http.StatusConflict, "conflict", message)
		return
	}
	slog.Error("delivery request", "err", err, "method", r.Method, "path", r.URL.Path)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}
