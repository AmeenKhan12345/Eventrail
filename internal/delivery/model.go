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

// ErrInvalidInput marks a field the service refused.
var ErrInvalidInput = errors.New("invalid input")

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

// ValidationError is a refused field. Message is safe to show to API clients.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrInvalidInput
}

// InvalidInput builds a ValidationError with a client-facing message.
func InvalidInput(message string) error {
	return &ValidationError{Message: message}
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
	EventType       string
	EndpointURL     string
	EndpointActive  bool
	EndpointDeleted bool
}

// Attempt is one recorded try for a delivery.
type Attempt struct {
	AttemptNumber   int
	StatusCode      *int
	LatencyMS       int
	FailureKind     string
	ErrorText       string
	ResponseExcerpt string
	CreatedAt       time.Time
}

// Detail is a delivery plus its attempts for GET /v1/deliveries/{id}.
type Detail struct {
	Delivery Delivery
	Attempts []Attempt
}

// ListFilter is the optional filters for GET /v1/deliveries.
type ListFilter struct {
	Status     string
	EndpointID uuid.UUID
	EventID    uuid.UUID
}
