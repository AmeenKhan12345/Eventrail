package account

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound is returned when a user or session lookup misses.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when signup email is already registered.
var ErrConflict = errors.New("conflict")

// ErrUnauthorized is returned for failed login or expired sessions.
var ErrUnauthorized = errors.New("unauthorized")

// ErrInvalidInput marks a refused field.
var ErrInvalidInput = errors.New("invalid input")

// ErrRateLimited means signup/login should retry later.
var ErrRateLimited = errors.New("rate limited")

// ValidationError carries a client-facing validation message.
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

// Conflict builds a ConflictError.
func Conflict(message string) error {
	return &ConflictError{Message: message}
}

// RateLimitedError carries how long a client should wait.
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	return ErrRateLimited.Error()
}

func (e *RateLimitedError) Unwrap() error {
	return ErrRateLimited
}

// User is an account belonging to one tenant. It never carries the password hash.
type User struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Email       string
	Role        string
	IsOperator  bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	LastLoginAt *time.Time
	DisabledAt  *time.Time
}

// Tenant is the org created at signup.
type Tenant struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Session is a server-side login session. TokenHash is the SHA-256 of the cookie value.
type Session struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	CreatedAt time.Time
	ExpiresAt time.Time
	UserAgent string
}

// SignupResult is returned after a successful signup.
type SignupResult struct {
	User   User
	Tenant Tenant
	Token  string
}

// LoginResult is returned after a successful login.
type LoginResult struct {
	User  User
	Token string
}
