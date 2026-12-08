package apikey

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound is returned when this tenant has no key with that id.
var ErrNotFound = errors.New("api key not found")

// ErrInvalidInput marks a refused field.
var ErrInvalidInput = errors.New("invalid input")

// ValidationError carries a client-facing message.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrInvalidInput
}

// InvalidInput builds a ValidationError.
func InvalidInput(message string) error {
	return &ValidationError{Message: message}
}

// Key is a tenant API key without the hash or plaintext secret.
type Key struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Name      string
	Prefix    string
	CreatedAt time.Time
	RevokedAt *time.Time
}

// CreateResult is a newly created key. Plaintext is shown once.
type CreateResult struct {
	Key       Key
	Plaintext string
}
