package event

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs event SQL. Every query is scoped to one tenant.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool. The caller owns the pool and closes it.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const eventColumns = `id, tenant_id, event_type, payload, webhook_body, idempotency_key, request_fingerprint, created_at`

// CreateWithFanOut inserts the event and one pending delivery per matching
// endpoint in a single transaction. id, createdAt, and webhookBody are the
// values the service already chose. A matching endpoint is active, not
// deleted, owned by the same tenant, and either has no event types or lists
// this event type.
//
// When idempotencyKey is set and that key already exists, the existing event
// is returned with replay true and no new deliveries. Its webhook body is left
// unchanged. A different fingerprint for the same key is ErrConflict. A nil
// key always inserts a new event.
func (s *Store) CreateWithFanOut(ctx context.Context, tenantID, id uuid.UUID, createdAt time.Time, eventType string, payload, webhookBody []byte, idempotencyKey *string, fingerprint string) (Event, int, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Event{}, 0, false, wrapErr("create event", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	event, inserted, err := insertEvent(ctx, tx, tenantID, id, createdAt, eventType, payload, webhookBody, idempotencyKey, fingerprint)
	if err != nil {
		return Event{}, 0, false, err
	}
	if !inserted {
		existing, err := eventByKey(ctx, tx, tenantID, *idempotencyKey)
		if err != nil {
			return Event{}, 0, false, err
		}
		if !sameFingerprint(existing.Fingerprint, fingerprint) {
			return Event{}, 0, false, ErrConflict
		}
		if err := tx.Commit(ctx); err != nil {
			return Event{}, 0, false, wrapErr("create event", err)
		}
		return existing, 0, true, nil
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO deliveries (tenant_id, event_id, endpoint_id, next_attempt_at)
		SELECT $1, $2, id, now()
		FROM endpoints
		WHERE tenant_id = $1
		  AND deleted_at IS NULL
		  AND is_active = true
		  AND (cardinality(event_types) = 0 OR $3 = ANY (event_types))
	`, tenantID, event.ID, eventType)
	if err != nil {
		return Event{}, 0, false, wrapErr("create deliveries", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Event{}, 0, false, wrapErr("create event", err)
	}
	return event, int(tag.RowsAffected()), false, nil
}

func insertEvent(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, createdAt time.Time, eventType string, payload, webhookBody []byte, idempotencyKey *string, fingerprint string) (Event, bool, error) {
	query := `
		INSERT INTO events (id, tenant_id, event_type, payload, webhook_body, idempotency_key, request_fingerprint, created_at)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8)
		RETURNING ` + eventColumns
	args := []any{id, tenantID, eventType, string(payload), string(webhookBody), idempotencyKey, fingerprint, createdAt}
	if idempotencyKey != nil {
		query = `
			INSERT INTO events (id, tenant_id, event_type, payload, webhook_body, idempotency_key, request_fingerprint, created_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8)
			ON CONFLICT (tenant_id, idempotency_key) WHERE idempotency_key IS NOT NULL
			DO NOTHING
			RETURNING ` + eventColumns
	}
	event, err := scanEvent(tx.QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, false, nil
	}
	if err != nil {
		return Event{}, false, wrapErr("create event", err)
	}
	return event, true, nil
}

func eventByKey(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, idempotencyKey string) (Event, error) {
	event, err := scanEvent(tx.QueryRow(ctx, `
		SELECT `+eventColumns+`
		FROM events
		WHERE tenant_id = $1 AND idempotency_key = $2
	`, tenantID, idempotencyKey))
	if err != nil {
		return Event{}, wrapErr("get event", err)
	}
	return event, nil
}

// Get loads one event for this tenant.
func (s *Store) Get(ctx context.Context, tenantID, id uuid.UUID) (Event, error) {
	event, err := scanEvent(s.pool.QueryRow(ctx, `
		SELECT `+eventColumns+`
		FROM events
		WHERE id = $1 AND tenant_id = $2
	`, id, tenantID))
	if err != nil {
		return Event{}, wrapErr("get event", err)
	}
	return event, nil
}

// List returns events for this tenant, newest first, after an optional cursor.
// eventType filters when non-empty. limitPlusOne should be the page size plus one.
func (s *Store) List(ctx context.Context, tenantID uuid.UUID, eventType string, createdAt time.Time, id uuid.UUID, limitPlusOne int) ([]Event, error) {
	query := `
		SELECT ` + eventColumns + `
		FROM events
		WHERE tenant_id = $1
	`
	args := []any{tenantID}
	arg := 2
	if eventType != "" {
		query += fmt.Sprintf(` AND event_type = $%d`, arg)
		args = append(args, eventType)
		arg++
	}
	if id != uuid.Nil {
		query += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d)`, arg, arg+1)
		args = append(args, createdAt, id)
		arg += 2
	}
	query += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, arg)
	args = append(args, limitPlusOne)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("list events: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	return events, nil
}

// ListDeliveries returns this event's deliveries for the tenant, newest first.
func (s *Store) ListDeliveries(ctx context.Context, tenantID, eventID uuid.UUID) ([]DeliverySummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, endpoint_id, status, attempt_count, next_attempt_at, completed_at
		FROM deliveries
		WHERE tenant_id = $1 AND event_id = $2
		ORDER BY created_at DESC, id DESC
	`, tenantID, eventID)
	if err != nil {
		return nil, fmt.Errorf("list event deliveries: %w", err)
	}
	defer rows.Close()

	var out []DeliverySummary
	for rows.Next() {
		var d DeliverySummary
		if err := rows.Scan(&d.ID, &d.EndpointID, &d.Status, &d.AttemptCount, &d.NextAttemptAt, &d.CompletedAt); err != nil {
			return nil, fmt.Errorf("list event deliveries: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list event deliveries: %w", err)
	}
	if out == nil {
		out = []DeliverySummary{}
	}
	return out, nil
}

func sameFingerprint(stored, got string) bool {
	if len(stored) != len(got) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(got)) == 1
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEvent(row rowScanner) (Event, error) {
	var event Event
	var fingerprint *string
	err := row.Scan(
		&event.ID,
		&event.TenantID,
		&event.Type,
		&event.Payload,
		&event.WebhookBody,
		&event.IdempotencyKey,
		&fingerprint,
		&event.CreatedAt,
	)
	if fingerprint != nil {
		event.Fingerprint = *fingerprint
	}
	return event, err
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
		return ErrConflict
	}
	return fmt.Errorf("%s: %w", action, err)
}
