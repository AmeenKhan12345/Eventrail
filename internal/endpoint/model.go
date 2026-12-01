package endpoint

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound is returned when this tenant has no live endpoint with that id.
var ErrNotFound = errors.New("endpoint not found")

// ErrConflict is returned when the tenant already has a live endpoint with that URL,
// or when a state change is refused (for example replaying a disabled endpoint).
var ErrConflict = errors.New("endpoint conflict")

// ErrInvalidInput marks a field the service refused.
// Attach the text an API client should see with InvalidInput.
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

// ReplayFailedResult is how many failed deliveries were reset for one endpoint.
type ReplayFailedResult struct {
	Replayed int
	HasMore  bool
}

// Endpoint is one webhook destination. It never carries the signing secret.
// An empty EventTypes list means the endpoint accepts every event type.
type Endpoint struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	URL                 string
	Description         string
	IsActive            bool
	DisabledReason      *string
	DisabledAt          *time.Time
	FailingSince        *time.Time
	ConsecutiveFailures int
	EventTypes          []string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}
