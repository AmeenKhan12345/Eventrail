package apikey

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
)

const maxNameLen = 100

// store is what the service needs. *Store satisfies it.
type store interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]Key, error)
	Create(ctx context.Context, tenantID uuid.UUID, name, prefix, hash string, createdBy *uuid.UUID) (Key, error)
	Revoke(ctx context.Context, tenantID, id uuid.UUID) error
}

// Service holds API key management rules.
type Service struct {
	store store
}

// NewService returns a service that uses the given store.
func NewService(s store) *Service {
	return &Service{store: s}
}

// List returns the tenant's keys (no hashes).
func (s *Service) List(ctx context.Context, tenantID uuid.UUID) ([]Key, error) {
	return s.store.List(ctx, tenantID)
}

// Create generates and stores a new key for the tenant.
func (s *Service) Create(ctx context.Context, tenantID uuid.UUID, createdBy uuid.UUID, name string) (CreateResult, error) {
	name = trimName(name)
	if utf8.RuneCountInString(name) > maxNameLen {
		return CreateResult{}, InvalidInput("name must be at most 100 characters")
	}
	plaintext, prefix, hash, err := auth.Generate()
	if err != nil {
		return CreateResult{}, err
	}
	createdByCopy := createdBy
	key, err := s.store.Create(ctx, tenantID, name, prefix, hash, &createdByCopy)
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Key: key, Plaintext: plaintext}, nil
}

// Revoke soft-revokes a key owned by the tenant.
func (s *Service) Revoke(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.store.Revoke(ctx, tenantID, id)
}

func trimName(name string) string {
	return strings.TrimSpace(name)
}
