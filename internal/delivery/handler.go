package delivery

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

// service is what the handler needs. *Service satisfies it.
type service interface {
	Cancel(ctx context.Context, tenantID, id uuid.UUID) error
	Replay(ctx context.Context, tenantID, id uuid.UUID) error
	List(ctx context.Context, tenantID uuid.UUID, filter ListFilter, cursor string, limit int) (ListPage, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (Detail, error)
}

// Handler serves delivery routes.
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
	r.Get("/", h.list)
	r.Get("/{id}", h.get)
	r.Post("/{id}/cancel", h.cancel)
	r.Post("/{id}/replay", h.replay)
	return r
}

type deliveryResponse struct {
	ID               uuid.UUID  `json:"id"`
	EventID          uuid.UUID  `json:"event_id"`
	EndpointID       uuid.UUID  `json:"endpoint_id"`
	Status           string     `json:"status"`
	AttemptCount     int        `json:"attempt_count"`
	AttemptsBase     int        `json:"attempts_base"`
	NextAttemptAt    time.Time  `json:"next_attempt_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	EventType        string     `json:"event_type"`
	EndpointURL      string     `json:"endpoint_url"`
	EndpointIsActive bool       `json:"endpoint_is_active"`
	EndpointDeleted  bool       `json:"endpoint_deleted"`
}

type attemptResponse struct {
	AttemptNumber   int       `json:"attempt_number"`
	StatusCode      *int      `json:"status_code"`
	LatencyMS       int       `json:"latency_ms"`
	FailureKind     string    `json:"failure_kind"`
	ErrorText       string    `json:"error_text"`
	ResponseExcerpt string    `json:"response_excerpt"`
	CreatedAt       time.Time `json:"created_at"`
}

type deliveryDetailResponse struct {
	deliveryResponse
	Attempts []attemptResponse `json:"attempts"`
}

type listResponse struct {
	Data       []deliveryResponse `json:"data"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	limit, err := queryInt(r, "limit")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid limit")
		return
	}
	filter, err := listFilterFromQuery(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", err.Error())
		return
	}
	page, err := h.svc.List(r.Context(), tenantID, filter, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	data := make([]deliveryResponse, 0, len(page.Deliveries))
	for _, d := range page.Deliveries {
		data = append(data, toDeliveryResponse(d))
	}
	httpx.WriteJSON(w, http.StatusOK, listResponse{Data: data, NextCursor: page.NextCursor})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	detail, err := h.svc.Get(r.Context(), tenantID, id)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	attempts := make([]attemptResponse, 0, len(detail.Attempts))
	for _, a := range detail.Attempts {
		attempts = append(attempts, attemptResponse{
			AttemptNumber:   a.AttemptNumber,
			StatusCode:      a.StatusCode,
			LatencyMS:       a.LatencyMS,
			FailureKind:     a.FailureKind,
			ErrorText:       a.ErrorText,
			ResponseExcerpt: a.ResponseExcerpt,
			CreatedAt:       a.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, deliveryDetailResponse{
		deliveryResponse: toDeliveryResponse(detail.Delivery),
		Attempts:         attempts,
	})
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

func listFilterFromQuery(r *http.Request) (ListFilter, error) {
	var filter ListFilter
	filter.Status = r.URL.Query().Get("status")
	if raw := r.URL.Query().Get("endpoint_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return ListFilter{}, errors.New("invalid endpoint_id")
		}
		filter.EndpointID = id
	}
	if raw := r.URL.Query().Get("event_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return ListFilter{}, errors.New("invalid event_id")
		}
		filter.EventID = id
	}
	return filter, nil
}

func toDeliveryResponse(d Delivery) deliveryResponse {
	return deliveryResponse{
		ID:               d.ID,
		EventID:          d.EventID,
		EndpointID:       d.EndpointID,
		Status:           d.Status,
		AttemptCount:     d.AttemptCount,
		AttemptsBase:     d.AttemptsBase,
		NextAttemptAt:    d.NextAttemptAt,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
		CompletedAt:      d.CompletedAt,
		EventType:        d.EventType,
		EndpointURL:      d.EndpointURL,
		EndpointIsActive: d.EndpointActive,
		EndpointDeleted:  d.EndpointDeleted,
	}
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

func queryInt(r *http.Request, name string) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, nil
	}
	return strconv.Atoi(raw)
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
