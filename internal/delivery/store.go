package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs cancel and replay SQL. Every query is scoped to one tenant.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool. The caller owns the pool and closes it.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const deliveryColumns = `
	d.id, d.tenant_id, d.event_id, d.endpoint_id, d.status, d.attempt_count, d.attempts_base,
	d.next_attempt_at, d.created_at, d.updated_at, d.completed_at,
	e.event_type, ep.url, ep.is_active, ep.deleted_at IS NOT NULL
`

// Get loads one delivery for this tenant, with event type and endpoint flags.
func (s *Store) Get(ctx context.Context, tenantID, id uuid.UUID) (Delivery, error) {
	delivery, err := scanDelivery(s.pool.QueryRow(ctx, `
		SELECT `+deliveryColumns+`
		FROM deliveries AS d
		JOIN events AS e ON e.id = d.event_id AND e.tenant_id = d.tenant_id
		JOIN endpoints AS ep ON ep.id = d.endpoint_id AND ep.tenant_id = d.tenant_id
		WHERE d.id = $1 AND d.tenant_id = $2
	`, id, tenantID))
	if err != nil {
		return Delivery{}, wrapErr("get delivery", err)
	}
	return delivery, nil
}

// Cancel marks a pending delivery cancelled. Zero rows means the delivery is
// missing for this tenant or is not pending; the caller must inspect Get.
func (s *Store) Cancel(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE deliveries
		SET status = 'cancelled',
		    completed_at = now(),
		    lease_until = NULL,
		    updated_at = now()
		WHERE id = $1
		  AND tenant_id = $2
		  AND status = 'pending'
	`, id, tenantID)
	if err != nil {
		return false, fmt.Errorf("cancel delivery: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// Replay puts a finished delivery back on the queue. Zero rows means the
// delivery is missing, still pending, or the guard lost a race.
func (s *Store) Replay(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE deliveries
		SET status = 'pending',
		    attempts_base = attempt_count,
		    next_attempt_at = now(),
		    lease_until = NULL,
		    completed_at = NULL,
		    updated_at = now()
		WHERE id = $1
		  AND tenant_id = $2
		  AND status IN ('succeeded', 'failed', 'cancelled')
	`, id, tenantID)
	if err != nil {
		return false, fmt.Errorf("replay delivery: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// List returns deliveries for this tenant, newest first, after an optional cursor.
// limitPlusOne should be the page size plus one.
//
// The keyset page is taken from deliveries alone (indexed), then events and
// endpoints are joined only for that small page — so wide joins never scan
// the whole history table.
func (s *Store) List(ctx context.Context, tenantID uuid.UUID, filter ListFilter, createdAt time.Time, id uuid.UUID, limitPlusOne int) ([]Delivery, error) {
	pageQuery := `
		SELECT id, tenant_id, event_id, endpoint_id, status, attempt_count, attempts_base,
		       next_attempt_at, created_at, updated_at, completed_at
		FROM deliveries
		WHERE tenant_id = $1
	`
	args := []any{tenantID}
	arg := 2
	if filter.Status != "" {
		pageQuery += fmt.Sprintf(` AND status = $%d`, arg)
		args = append(args, filter.Status)
		arg++
	}
	if filter.EndpointID != uuid.Nil {
		pageQuery += fmt.Sprintf(` AND endpoint_id = $%d`, arg)
		args = append(args, filter.EndpointID)
		arg++
	}
	if filter.EventID != uuid.Nil {
		pageQuery += fmt.Sprintf(` AND event_id = $%d`, arg)
		args = append(args, filter.EventID)
		arg++
	}
	if id != uuid.Nil {
		pageQuery += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d)`, arg, arg+1)
		args = append(args, createdAt, id)
		arg += 2
	}
	pageQuery += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, arg)
	args = append(args, limitPlusOne)

	query := `
		SELECT p.id, p.tenant_id, p.event_id, p.endpoint_id, p.status, p.attempt_count, p.attempts_base,
		       p.next_attempt_at, p.created_at, p.updated_at, p.completed_at,
		       e.event_type, ep.url, ep.is_active, ep.deleted_at IS NOT NULL
		FROM (` + pageQuery + `) AS p
		JOIN events AS e ON e.id = p.event_id AND e.tenant_id = p.tenant_id
		JOIN endpoints AS ep ON ep.id = p.endpoint_id AND ep.tenant_id = p.tenant_id
		ORDER BY p.created_at DESC, p.id DESC
	`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list deliveries: %w", err)
	}
	defer rows.Close()

	var out []Delivery
	for rows.Next() {
		delivery, err := scanDelivery(rows)
		if err != nil {
			return nil, fmt.Errorf("list deliveries: %w", err)
		}
		out = append(out, delivery)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list deliveries: %w", err)
	}
	return out, nil
}

// ListAttempts returns attempts for one delivery owned by this tenant.
func (s *Store) ListAttempts(ctx context.Context, tenantID, deliveryID uuid.UUID) ([]Attempt, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT attempt_number, status_code, latency_ms, failure_kind, error_text, response_excerpt, created_at
		FROM delivery_attempts
		WHERE tenant_id = $1 AND delivery_id = $2
		ORDER BY attempt_number
	`, tenantID, deliveryID)
	if err != nil {
		return nil, fmt.Errorf("list delivery attempts: %w", err)
	}
	defer rows.Close()

	var out []Attempt
	for rows.Next() {
		var a Attempt
		if err := rows.Scan(
			&a.AttemptNumber,
			&a.StatusCode,
			&a.LatencyMS,
			&a.FailureKind,
			&a.ErrorText,
			&a.ResponseExcerpt,
			&a.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("list delivery attempts: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list delivery attempts: %w", err)
	}
	if out == nil {
		out = []Attempt{}
	}
	return out, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDelivery(row rowScanner) (Delivery, error) {
	var delivery Delivery
	err := row.Scan(
		&delivery.ID,
		&delivery.TenantID,
		&delivery.EventID,
		&delivery.EndpointID,
		&delivery.Status,
		&delivery.AttemptCount,
		&delivery.AttemptsBase,
		&delivery.NextAttemptAt,
		&delivery.CreatedAt,
		&delivery.UpdatedAt,
		&delivery.CompletedAt,
		&delivery.EventType,
		&delivery.EndpointURL,
		&delivery.EndpointActive,
		&delivery.EndpointDeleted,
	)
	return delivery, err
}

func wrapErr(action string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("%s: %w", action, err)
}
