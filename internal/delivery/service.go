package delivery

import (
	"context"

	"github.com/google/uuid"
)

// deliveryStore is what the service needs. *Store satisfies it.
type deliveryStore interface {
	Get(ctx context.Context, tenantID, id uuid.UUID) (Delivery, error)
	Cancel(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	Replay(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
}

// Service holds cancel and replay rules.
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
