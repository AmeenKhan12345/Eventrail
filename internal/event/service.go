package event

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/page"
)

const maxIdempotencyKeyLen = 255

// eventTypePattern matches the endpoint package rule for one event type name.
var eventTypePattern = regexp.MustCompile(`^[a-z0-9_.-]{1,100}$`)

// store is the data access the service needs. *Store satisfies it.
type store interface {
	CreateWithFanOut(ctx context.Context, tenantID, id uuid.UUID, createdAt time.Time, eventType string, payload, webhookBody []byte, idempotencyKey *string, fingerprint string) (Event, int, bool, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (Event, error)
	List(ctx context.Context, tenantID uuid.UUID, eventType string, createdAt time.Time, id uuid.UUID, limitPlusOne int) ([]Event, error)
	ListDeliveries(ctx context.Context, tenantID, eventID uuid.UUID) ([]DeliverySummary, error)
}

// Service checks an ingested event, then stores it and its deliveries.
type Service struct {
	store store
}

// NewService returns a service that calls the given store.
func NewService(s store) *Service {
	return &Service{store: s}
}

// Ingest validates the event and stores it. rawBody is the exact request bytes
// and is hashed into the idempotency fingerprint. An empty idempotency key
// means the caller did not send one. The bool is true when the key replayed
// an existing event.
func (s *Service) Ingest(ctx context.Context, tenantID uuid.UUID, eventType string, payload []byte, idempotencyKey string, rawBody []byte) (Event, int, bool, error) {
	if !eventTypePattern.MatchString(eventType) {
		return Event{}, 0, false, InvalidInput("event type is invalid")
	}
	if !isJSONObject(payload) {
		return Event{}, 0, false, InvalidInput("payload must be a json object")
	}
	if utf8.RuneCountInString(idempotencyKey) > maxIdempotencyKeyLen {
		return Event{}, 0, false, InvalidInput("idempotency key must be at most 255 characters")
	}
	var key *string
	if idempotencyKey != "" {
		key = &idempotencyKey
	}
	id := uuid.New()
	createdAt := time.Now().UTC()
	webhookBody, err := marshalEnvelope(id, eventType, createdAt, payload)
	if err != nil {
		return Event{}, 0, false, err
	}
	return s.store.CreateWithFanOut(ctx, tenantID, id, createdAt, eventType, payload, webhookBody, key, fingerprint(rawBody))
}

// marshalEnvelope builds the webhook body once. data keeps the caller's JSON
// bytes, so the payload is not encoded a second time.
func marshalEnvelope(id uuid.UUID, eventType string, createdAt time.Time, payload []byte) ([]byte, error) {
	body, err := json.Marshal(struct {
		ID        uuid.UUID       `json:"id"`
		Type      string          `json:"type"`
		CreatedAt time.Time       `json:"created_at"`
		Data      json.RawMessage `json:"data"`
	}{
		ID:        id,
		Type:      eventType,
		CreatedAt: createdAt,
		Data:      json.RawMessage(payload),
	})
	if err != nil {
		return nil, fmt.Errorf("marshal webhook body: %w", err)
	}
	return body, nil
}

func isJSONObject(payload []byte) bool {
	trimmed := bytes.TrimSpace(payload)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}

func fingerprint(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// ListPage is one page of events plus an opaque cursor for the next page.
type ListPage struct {
	Events     []Event
	NextCursor string
}

// List returns events for this tenant, newest first. An empty eventType means every type.
func (s *Service) List(ctx context.Context, tenantID uuid.UUID, eventType, cursor string, limit int) (ListPage, error) {
	if eventType != "" && !eventTypePattern.MatchString(eventType) {
		return ListPage{}, InvalidInput("event type is invalid")
	}
	cur, err := page.Decode(cursor)
	if err != nil {
		return ListPage{}, InvalidInput("cursor is invalid")
	}
	limit = page.ClampLimit(limit)
	events, err := s.store.List(ctx, tenantID, eventType, cur.CreatedAt, cur.ID, limit+1)
	if err != nil {
		return ListPage{}, err
	}
	out := ListPage{Events: events}
	if len(out.Events) > limit {
		last := out.Events[limit-1]
		out.NextCursor = page.Encode(page.Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
		out.Events = out.Events[:limit]
	}
	if out.Events == nil {
		out.Events = []Event{}
	}
	return out, nil
}

// Get returns one event and its deliveries for this tenant.
func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (Detail, error) {
	event, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		return Detail{}, err
	}
	deliveries, err := s.store.ListDeliveries(ctx, tenantID, id)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Event: event, Deliveries: deliveries}, nil
}
