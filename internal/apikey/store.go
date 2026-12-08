package apikey

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs API key SQL scoped to one tenant.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool. The caller owns the pool and closes it.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const keyColumns = `id, tenant_id, name, key_prefix, created_at, revoked_at`

// List returns the tenant's keys, newest first. Hash is never selected.
func (s *Store) List(ctx context.Context, tenantID uuid.UUID) ([]Key, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+keyColumns+`
		FROM api_keys
		WHERE tenant_id = $1
		ORDER BY created_at DESC, id DESC
	`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()

	out := []Key{}
	for rows.Next() {
		key, err := scanKey(rows)
		if err != nil {
			return nil, fmt.Errorf("list api keys: %w", err)
		}
		out = append(out, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	return out, nil
}

// Create inserts a key for the tenant.
func (s *Store) Create(ctx context.Context, tenantID uuid.UUID, name, prefix, hash string, createdBy *uuid.UUID) (Key, error) {
	key, err := scanKey(s.pool.QueryRow(ctx, `
		INSERT INTO api_keys (tenant_id, name, key_prefix, key_hash, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+keyColumns,
		tenantID, name, prefix, hash, createdBy))
	if err != nil {
		return Key{}, fmt.Errorf("create api key: %w", err)
	}
	return key, nil
}

// Revoke sets revoked_at for a live key owned by the tenant.
func (s *Store) Revoke(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE api_keys
		SET revoked_at = now()
		WHERE id = $1
		  AND tenant_id = $2
		  AND revoked_at IS NULL
	`, id, tenantID)
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// Distinguish missing vs already revoked: both are 404 for this tenant.
		var exists bool
		err := s.pool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM api_keys WHERE id = $1 AND tenant_id = $2
			)
		`, id, tenantID).Scan(&exists)
		if err != nil {
			return fmt.Errorf("revoke api key: %w", err)
		}
		if !exists {
			return ErrNotFound
		}
		// Already revoked — treat as success for idempotency, or 404?
		// Spec: "404 if the key is not in this tenant" — revoked keys are still in tenant.
		// Setting revoked_at again on already revoked: RowsAffected 0. Return success via
		// allowing already-revoked to be NotFound only when missing. For already revoked,
		// return nil (idempotent) — or 404. Spec says DELETE sets revoked_at; 404 if not in tenant.
		// Already revoked is still in tenant — return nil.
		return nil
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanKey(row rowScanner) (Key, error) {
	var key Key
	err := row.Scan(&key.ID, &key.TenantID, &key.Name, &key.Prefix, &key.CreatedAt, &key.RevokedAt)
	return key, err
}

func wrapNotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
