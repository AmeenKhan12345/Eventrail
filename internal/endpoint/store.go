package endpoint

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs endpoint SQL. Every query is scoped to one tenant and ignores
// soft-deleted rows.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool. The caller owns the pool and closes it.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const endpointColumns = `id, tenant_id, url, description, is_active, disabled_reason, disabled_at, failing_since, consecutive_failures, event_types, created_at, updated_at`

const replayFailedLimit = 1000

// Create inserts a live endpoint and returns the stored row. The secret column
// is ciphertext only. A nil event type list is stored as an empty array.
func (s *Store) Create(ctx context.Context, tenantID uuid.UUID, url, description string, secretCiphertext []byte, eventTypes []string) (Endpoint, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO endpoints (tenant_id, url, description, secret_ciphertext, event_types)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+endpointColumns,
		tenantID, url, description, secretCiphertext, typesOrEmpty(eventTypes))
	endpoint, err := scanEndpoint(row)
	if err != nil {
		return Endpoint{}, wrapErr("create endpoint", err)
	}
	return endpoint, nil
}

// Get returns one live endpoint owned by the tenant.
func (s *Store) Get(ctx context.Context, tenantID, id uuid.UUID) (Endpoint, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+endpointColumns+`
		FROM endpoints
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL
	`, tenantID, id)
	endpoint, err := scanEndpoint(row)
	if err != nil {
		return Endpoint{}, wrapErr("get endpoint", err)
	}
	return endpoint, nil
}

// List returns the tenant's live endpoints, newest first.
func (s *Store) List(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]Endpoint, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+endpointColumns+`
		FROM endpoints
		WHERE tenant_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC, id ASC
		LIMIT $2 OFFSET $3
	`, tenantID, limit, offset)
	if err != nil {
		return nil, wrapErr("list endpoints", err)
	}
	defer rows.Close()

	endpoints := []Endpoint{}
	for rows.Next() {
		endpoint, err := scanEndpoint(rows)
		if err != nil {
			return nil, wrapErr("list endpoints", err)
		}
		endpoints = append(endpoints, endpoint)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapErr("list endpoints", err)
	}
	return endpoints, nil
}

// Update changes only the fields whose pointers are non-nil and always sets updated_at.
// Setting is_active=false records a manual disable. Setting is_active=true clears
// disable metadata and resets the failure streak counters.
func (s *Store) Update(ctx context.Context, tenantID, id uuid.UUID, url, description *string, isActive *bool, eventTypes *[]string) (Endpoint, error) {
	sets := []string{"updated_at = now()"}
	args := []any{tenantID, id}
	if url != nil {
		args = append(args, *url)
		sets = append(sets, fmt.Sprintf("url = $%d", len(args)))
	}
	if description != nil {
		args = append(args, *description)
		sets = append(sets, fmt.Sprintf("description = $%d", len(args)))
	}
	if isActive != nil {
		if *isActive {
			sets = append(sets,
				"is_active = true",
				"disabled_reason = NULL",
				"disabled_at = NULL",
				"failing_since = NULL",
				"consecutive_failures = 0",
			)
		} else {
			sets = append(sets,
				"is_active = false",
				"disabled_reason = 'manual'",
				"disabled_at = now()",
			)
		}
	}
	if eventTypes != nil {
		args = append(args, typesOrEmpty(*eventTypes))
		sets = append(sets, fmt.Sprintf("event_types = $%d", len(args)))
	}

	query := `
		UPDATE endpoints
		SET ` + strings.Join(sets, ", ") + `
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL
		RETURNING ` + endpointColumns
	endpoint, err := scanEndpoint(s.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return Endpoint{}, wrapErr("update endpoint", err)
	}
	return endpoint, nil
}

// ReplayFailed resets up to 1000 failed deliveries for this live, active endpoint.
// Oldest failures are replayed first. hasMore is true when more failed rows remain.
func (s *Store) ReplayFailed(ctx context.Context, tenantID, endpointID uuid.UUID) (ReplayFailedResult, error) {
	var isActive bool
	var deleted bool
	err := s.pool.QueryRow(ctx, `
		SELECT is_active, deleted_at IS NOT NULL
		FROM endpoints
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, endpointID).Scan(&isActive, &deleted)
	if err != nil {
		return ReplayFailedResult{}, wrapErr("replay failed deliveries", err)
	}
	if deleted {
		return ReplayFailedResult{}, Conflict("endpoint is deleted")
	}
	if !isActive {
		return ReplayFailedResult{}, Conflict("endpoint is disabled")
	}

	tag, err := s.pool.Exec(ctx, `
		WITH candidates AS (
			SELECT id
			FROM deliveries
			WHERE tenant_id = $1
			  AND endpoint_id = $2
			  AND status = 'failed'
			ORDER BY completed_at ASC NULLS LAST, created_at ASC, id ASC
			LIMIT $3
		)
		UPDATE deliveries AS d
		SET status = 'pending',
		    attempts_base = d.attempt_count,
		    next_attempt_at = now(),
		    lease_until = NULL,
		    completed_at = NULL,
		    updated_at = now()
		FROM candidates AS c
		WHERE d.id = c.id
		  AND d.tenant_id = $1
	`, tenantID, endpointID, replayFailedLimit)
	if err != nil {
		return ReplayFailedResult{}, fmt.Errorf("replay failed deliveries: %w", err)
	}

	var remaining int
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM deliveries
		WHERE tenant_id = $1
		  AND endpoint_id = $2
		  AND status = 'failed'
	`, tenantID, endpointID).Scan(&remaining); err != nil {
		return ReplayFailedResult{}, fmt.Errorf("replay failed deliveries: %w", err)
	}

	return ReplayFailedResult{
		Replayed: int(tag.RowsAffected()),
		HasMore:  remaining > 0,
	}, nil
}

// SoftDelete marks the tenant's live endpoint deleted. A missing or already
// deleted row is ErrNotFound.
func (s *Store) SoftDelete(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE endpoints
		SET deleted_at = now()
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL
	`, tenantID, id)
	if err != nil {
		return wrapErr("delete endpoint", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RotateSecret replaces the ciphertext for the tenant's live endpoint.
func (s *Store) RotateSecret(ctx context.Context, tenantID, id uuid.UUID, secretCiphertext []byte) (Endpoint, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE endpoints
		SET secret_ciphertext = $3, updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL
		RETURNING `+endpointColumns,
		tenantID, id, secretCiphertext)
	endpoint, err := scanEndpoint(row)
	if err != nil {
		return Endpoint{}, wrapErr("rotate endpoint secret", err)
	}
	return endpoint, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEndpoint(row rowScanner) (Endpoint, error) {
	var endpoint Endpoint
	err := row.Scan(
		&endpoint.ID,
		&endpoint.TenantID,
		&endpoint.URL,
		&endpoint.Description,
		&endpoint.IsActive,
		&endpoint.DisabledReason,
		&endpoint.DisabledAt,
		&endpoint.FailingSince,
		&endpoint.ConsecutiveFailures,
		&endpoint.EventTypes,
		&endpoint.CreatedAt,
		&endpoint.UpdatedAt,
	)
	if endpoint.EventTypes == nil {
		endpoint.EventTypes = []string{}
	}
	return endpoint, err
}

func typesOrEmpty(types []string) []string {
	if types == nil {
		return []string{}
	}
	return types
}

func wrapErr(action string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Conflict("endpoint already exists")
	}
	return fmt.Errorf("%s: %w", action, err)
}
