package delivery

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound is returned when this tenant has no delivery with that id.
var ErrNotFound = errors.New("delivery not found")

// ErrConflict is returned when cancel or replay is refused for the delivery's state.
var ErrConflict = errors.New("delivery conflict")

// ConflictError carries a client-facing conflict message.
type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string {
	return e.Message
}

func (e *ConflictError) Unwrap() error {
	return ErrConflict
}

// Conflict builds a ConflictError with a client-facing message.
func Conflict(message string) error {
	return &ConflictError{Message: message}
}

// Delivery is one fan-out job for an event and an endpoint.
type Delivery struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	EventID         uuid.UUID
	EndpointID      uuid.UUID
	Status          string
	AttemptCount    int
	AttemptsBase    int
	NextAttemptAt   time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	CompletedAt     *time.Time
	EndpointURL     string
	EndpointActive  bool
	EndpointDeleted bool
}
