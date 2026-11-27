package event

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

const maxBodyBytes = 256 << 10

// service is what the handler needs. *Service satisfies it.
type service interface {
	Ingest(ctx context.Context, tenantID uuid.UUID, eventType string, payload []byte, idempotencyKey string, rawBody []byte) (Event, int, bool, error)
	List(ctx context.Context, tenantID uuid.UUID, eventType, cursor string, limit int) (ListPage, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (Detail, error)
}

// Handler serves event routes. The tenant id comes from the request context.
type Handler struct {
	svc service
}

// NewHandler returns a handler that calls the given service.
func NewHandler(svc service) *Handler {
	return &Handler{svc: svc}
}

// Routes returns the event routes. Mount them behind auth.Tenant.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/", h.create)
	r.Get("/", h.list)
	r.Get("/{id}", h.get)
	return r
}

type ingestRequest struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type ingestResponse struct {
	ID                uuid.UUID `json:"id"`
	Type              string    `json:"type"`
	CreatedAt         time.Time `json:"created_at"`
	DeliveriesCreated int       `json:"deliveries_created"`
}

type eventResponse struct {
	ID        uuid.UUID       `json:"id"`
	Type      string          `json:"type"`
	CreatedAt time.Time       `json:"created_at"`
	Data      json.RawMessage `json:"data"`
}

type deliverySummaryResponse struct {
	ID            uuid.UUID  `json:"id"`
	EndpointID    uuid.UUID  `json:"endpoint_id"`
	Status        string     `json:"status"`
	AttemptCount  int        `json:"attempt_count"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

type eventDetailResponse struct {
	eventResponse
	Deliveries []deliverySummaryResponse `json:"deliveries"`
}

type listResponse struct {
	Data       []eventResponse `json:"data"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantID(w, r)
	if !ok {
		return
	}
	body, err := readBody(w, r)
	if err != nil {
		writeReadError(w, err)
		return
	}
	var req ingestRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	created, n, replay, err := h.svc.Ingest(r.Context(), tenantID, req.Type, req.Payload, r.Header.Get("Idempotency-Key"), body)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	httpx.WriteJSON(w, status, ingestResponse{
		ID:                created.ID,
		Type:              created.Type,
		CreatedAt:         created.CreatedAt,
		DeliveriesCreated: n,
	})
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
	page, err := h.svc.List(r.Context(), tenantID, r.URL.Query().Get("type"), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	data := make([]eventResponse, 0, len(page.Events))
	for _, event := range page.Events {
		data = append(data, toEventResponse(event))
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
	deliveries := make([]deliverySummaryResponse, 0, len(detail.Deliveries))
	for _, d := range detail.Deliveries {
		deliveries = append(deliveries, deliverySummaryResponse{
			ID:            d.ID,
			EndpointID:    d.EndpointID,
			Status:        d.Status,
			AttemptCount:  d.AttemptCount,
			NextAttemptAt: d.NextAttemptAt,
			CompletedAt:   d.CompletedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, eventDetailResponse{
		eventResponse: toEventResponse(detail.Event),
		Deliveries:    deliveries,
	})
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

func toEventResponse(event Event) eventResponse {
	data := json.RawMessage(event.Payload)
	if len(data) == 0 {
		data = json.RawMessage(`{}`)
	}
	return eventResponse{
		ID:        event.ID,
		Type:      event.Type,
		CreatedAt: event.CreatedAt,
		Data:      data,
	}
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	return io.ReadAll(r.Body)
}

func writeReadError(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "invalid_input", "body too large")
		return
	}
	httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid json")
}

// writeServiceError is the only place service errors become HTTP responses.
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
		httpx.WriteError(w, http.StatusNotFound, "not_found", "event not found")
		return
	}
	if errors.Is(err, ErrConflict) {
		httpx.WriteError(w, http.StatusConflict, "conflict", ErrConflict.Error())
		return
	}
	slog.Error("event request", "err", err, "method", r.Method, "path", r.URL.Path)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}
