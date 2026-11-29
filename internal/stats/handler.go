package stats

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
	Summary(ctx context.Context, tenantID uuid.UUID, windowRaw string) (Summary, error)
	DeliverySeries(ctx context.Context, tenantID uuid.UUID, windowRaw, bucketRaw string) (DeliverySeries, error)
	Endpoints(ctx context.Context, tenantID uuid.UUID, windowRaw string) (EndpointStats, error)
	Queue(ctx context.Context) (QueueStats, error)
	OperatorSummary(ctx context.Context, windowRaw string) (OperatorSummary, error)
}

// Handler serves stats routes.
type Handler struct {
	svc service
}

// NewHandler returns a handler that calls the given service.
func NewHandler(svc service) *Handler {
	return &Handler{svc: svc}
}

// Routes returns tenant stats routes. Mount them behind auth.Tenant.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/summary", h.summary)
	r.Get("/deliveries", h.deliveries)
	r.Get("/endpoints", h.endpoints)
	return r
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Summary(r.Context(), tenantID, r.URL.Query().Get("window"))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) deliveries(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.DeliverySeries(r.Context(), tenantID, r.URL.Query().Get("window"), r.URL.Query().Get("bucket"))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) endpoints(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Endpoints(r.Context(), tenantID, r.URL.Query().Get("window"))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func tenantID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := auth.TenantID(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return uuid.UUID{}, false
	}
	return id, true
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
	slog.Error("stats request", "err", err, "method", r.Method, "path", r.URL.Path)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}
