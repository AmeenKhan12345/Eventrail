package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when no API key has this prefix, or no live session matches.
var ErrNotFound = errors.New("not found")

// Key is the stored material needed to authenticate a tenant API key.
type Key struct {
	TenantID uuid.UUID
	Hash     string
	Revoked  bool
}

// SessionUser is a live session joined to an enabled user.
type SessionUser struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// Store reads API keys and sessions. The caller owns the pool.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// GetByPrefix loads the key row for a lookup prefix. It does not update last_used_at.
func (s *Store) GetByPrefix(ctx context.Context, prefix string) (Key, error) {
	var key Key
	err := s.pool.QueryRow(ctx, `
		SELECT tenant_id, key_hash, revoked_at IS NOT NULL
		FROM api_keys
		WHERE key_prefix = $1
	`, prefix).Scan(&key.TenantID, &key.Hash, &key.Revoked)
	if err != nil {
		return Key{}, wrapErr(err)
	}
	return key, nil
}

// GetSessionUser loads an unexpired session whose user is not disabled.
func (s *Store) GetSessionUser(ctx context.Context, tokenHash string) (SessionUser, error) {
	var out SessionUser
	err := s.pool.QueryRow(ctx, `
		SELECT u.tenant_id, u.id
		FROM sessions AS s
		JOIN users AS u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.expires_at > now()
		  AND u.disabled_at IS NULL
	`, tokenHash).Scan(&out.TenantID, &out.UserID)
	if err != nil {
		return SessionUser{}, wrapErr(err)
	}
	return out, nil
}

// UserIsOperator returns the current users.is_operator flag for a live user id.
// OperatorAccess calls this on every request so demotion takes effect immediately.
func (s *Store) UserIsOperator(ctx context.Context, userID uuid.UUID) (bool, error) {
	var isOperator bool
	err := s.pool.QueryRow(ctx, `
		SELECT is_operator
		FROM users
		WHERE id = $1
		  AND disabled_at IS NULL
	`, userID).Scan(&isOperator)
	if err != nil {
		return false, wrapErr(err)
	}
	return isOperator, nil
}

func wrapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("auth store: %w", err)
}
