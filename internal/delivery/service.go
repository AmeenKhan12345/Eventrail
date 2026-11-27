package delivery

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/page"
)

var allowedStatuses = map[string]struct{}{
	"pending":   {},
	"succeeded": {},
	"failed":    {},
	"cancelled": {},
}

// deliveryStore is what the service needs. *Store satisfies it.
type deliveryStore interface {
	Get(ctx context.Context, tenantID, id uuid.UUID) (Delivery, error)
	Cancel(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	Replay(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	List(ctx context.Context, tenantID uuid.UUID, filter ListFilter, createdAt time.Time, id uuid.UUID, limitPlusOne int) ([]Delivery, error)
	ListAttempts(ctx context.Context, tenantID, deliveryID uuid.UUID) ([]Attempt, error)
}

// Service holds cancel, replay, and read rules.
type Service struct {
	store deliveryStore
}

// NewService returns a service that calls the given store.
func NewService(store deliveryStore) *Service {
	return &Service{store: store}
}

// Cancel stops a pending delivery. A row that is already finished is a conflict.
func (s *Service) Cancel(ctx context.Context, tenantID, id uuid.UUID) error {
	ok, err := s.store.Cancel(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if _, err := s.store.Get(ctx, tenantID, id); err != nil {
		return err
	}
	return Conflict("delivery is not pending")
}

// Replay queues a finished delivery again. Pending deliveries and unavailable
// endpoints are conflicts. The endpoint's current URL is used on the next claim.
func (s *Service) Replay(ctx context.Context, tenantID, id uuid.UUID) error {
	delivery, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if delivery.Status == "pending" {
		return Conflict("delivery is pending")
	}
	if delivery.EndpointDeleted {
		return Conflict("endpoint is deleted")
	}
	if !delivery.EndpointActive {
		return Conflict("endpoint is not active")
	}
	ok, err := s.store.Replay(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if !ok {
		return Conflict("delivery is pending")
	}
	return nil
}

// ListPage is one page of deliveries plus an opaque cursor for the next page.
type ListPage struct {
	Deliveries []Delivery
	NextCursor string
}

// List returns deliveries for this tenant, newest first.
func (s *Service) List(ctx context.Context, tenantID uuid.UUID, filter ListFilter, cursor string, limit int) (ListPage, error) {
	if filter.Status != "" {
		if _, ok := allowedStatuses[filter.Status]; !ok {
			return ListPage{}, InvalidInput("status is invalid")
		}
	}
	cur, err := page.Decode(cursor)
	if err != nil {
		return ListPage{}, InvalidInput("cursor is invalid")
	}
	limit = page.ClampLimit(limit)
	deliveries, err := s.store.List(ctx, tenantID, filter, cur.CreatedAt, cur.ID, limit+1)
	if err != nil {
		return ListPage{}, err
	}
	out := ListPage{Deliveries: deliveries}
	if len(out.Deliveries) > limit {
		last := out.Deliveries[limit-1]
		out.NextCursor = page.Encode(page.Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
		out.Deliveries = out.Deliveries[:limit]
	}
	if out.Deliveries == nil {
		out.Deliveries = []Delivery{}
	}
	return out, nil
}

// Get returns one delivery and its attempts for this tenant.
func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (Detail, error) {
	delivery, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		return Detail{}, err
	}
	attempts, err := s.store.ListAttempts(ctx, tenantID, id)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Delivery: delivery, Attempts: attempts}, nil
}
