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

// ErrStaleClaim means this claim no longer owns the delivery.
// A newer claim, or a result already recorded for this one, got there first.
var ErrStaleClaim = errors.New("stale delivery claim")

// OutcomeKind says how a claimed delivery finishes.
type OutcomeKind string

const (
	// OutcomeSuccess marks the delivery succeeded.
	OutcomeSuccess OutcomeKind = "success"
	// OutcomeRetry puts the delivery back, to be claimed after Delay.
	OutcomeRetry OutcomeKind = "retry"
	// OutcomeFailure marks the delivery failed on its last attempt.
	OutcomeFailure OutcomeKind = "failure"
)

// Outcome is the decision for one claimed delivery. Delay is used only for a retry.
type Outcome struct {
	Kind  OutcomeKind
	Delay time.Duration
}

// Claimed is one delivery a worker owns until the lease ends or the result is recorded.
// SecretCiphertext is the encrypted endpoint secret. Callers must not log it.
// AttemptsBase is the attempt_count frozen at the last replay. Attempts in this
// run are AttemptCount - AttemptsBase.
type Claimed struct {
	DeliveryID       uuid.UUID
	TenantID         uuid.UUID
	EndpointID       uuid.UUID
	AttemptCount     int
	AttemptsBase     int
	EventID          uuid.UUID
	WebhookBody      string
	URL              string
	SecretCiphertext []byte
	IsActive         bool
	DeletedAt        *time.Time
}

const (
	defaultDisableMinFailures = 10
	defaultDisableAfter       = 72 * time.Hour
)

// QueueStore claims due deliveries and records one attempt.
// The worker is the caller. This type does not send HTTP.
type QueueStore struct {
	pool               *pgxpool.Pool
	disableMinFailures int
	disableAfter       time.Duration
	now                func() time.Time
}

// NewQueueStore wraps a pool with default auto-disable thresholds
// (10 failures and 72h). The caller owns the pool and closes it.
func NewQueueStore(pool *pgxpool.Pool) *QueueStore {
	return NewQueueStoreWithConfig(pool, QueueConfig{})
}

// QueueConfig is the protective-control settings RecordResult uses.
// Zero DisableMinFailures, DisableAfter, and Now use the defaults.
type QueueConfig struct {
	DisableMinFailures int
	DisableAfter       time.Duration
	Now                func() time.Time
}

// NewQueueStoreWithConfig wraps a pool with the given auto-disable settings.
func NewQueueStoreWithConfig(pool *pgxpool.Pool, cfg QueueConfig) *QueueStore {
	if cfg.DisableMinFailures == 0 {
		cfg.DisableMinFailures = defaultDisableMinFailures
	}
	if cfg.DisableAfter == 0 {
		cfg.DisableAfter = defaultDisableAfter
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &QueueStore{
		pool:               pool,
		disableMinFailures: cfg.DisableMinFailures,
		disableAfter:       cfg.DisableAfter,
		now:                cfg.Now,
	}
}

// Claim takes one due delivery and returns. The statement ends before Claim
// returns, so no transaction stays open while the caller does its HTTP work.
//
// A due row is pending, its next_attempt_at has arrived, and nobody holds a
// live lease. lease is how long this claim owns the row. attempt_count
// increases here, before the HTTP call, and next_attempt_at is left unchanged.
// The worker reads every tenant's queue; each returned row still carries its tenant_id.
// A nil Claimed and a nil error means nothing is due.
func (s *QueueStore) Claim(ctx context.Context, lease time.Duration) (*Claimed, error) {
	if lease <= 0 {
		return nil, fmt.Errorf("claim delivery: lease must be positive")
	}
	var claimed Claimed
	err := s.pool.QueryRow(ctx, `
		UPDATE deliveries AS d
		SET attempt_count = d.attempt_count + 1,
		    lease_until = now() + ($1 * interval '1 millisecond'),
		    updated_at = now()
		FROM events AS e, endpoints AS ep
		WHERE d.id = (
		    SELECT id
		    FROM deliveries
		    WHERE status = 'pending'
		      AND next_attempt_at <= now()
		      AND (lease_until IS NULL OR lease_until <= now())
		    ORDER BY next_attempt_at, id
		    FOR UPDATE SKIP LOCKED
		    LIMIT 1
		)
		  AND e.id = d.event_id
		  AND e.tenant_id = d.tenant_id
		  AND ep.id = d.endpoint_id
		  AND ep.tenant_id = d.tenant_id
		RETURNING d.id, d.tenant_id, d.endpoint_id, d.attempt_count, d.attempts_base, d.event_id,
		          e.webhook_body, ep.url, ep.secret_ciphertext, ep.is_active, ep.deleted_at
	`, lease.Milliseconds()).Scan(
		&claimed.DeliveryID,
		&claimed.TenantID,
		&claimed.EndpointID,
		&claimed.AttemptCount,
		&claimed.AttemptsBase,
		&claimed.EventID,
		&claimed.WebhookBody,
		&claimed.URL,
		&claimed.SecretCiphertext,
		&claimed.IsActive,
		&claimed.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim delivery: %w", err)
	}
	return &claimed, nil
}

// RecordResult finishes a claim in one transaction. The delivery update is
// guarded by the attempt_count from the claim and by status pending. Zero
// rows means a newer claim owns the row, or this result was already recorded:
// the transaction rolls back and returns ErrStaleClaim, and no attempt is inserted.
// The attempt row is inserted only after that guard matches.
// The delivery row is always updated first, then the endpoint row, so every
// writer takes locks in the same order.
func (s *QueueStore) RecordResult(ctx context.Context, claimed *Claimed, result Result, outcome Outcome) error {
	if claimed == nil {
		return fmt.Errorf("record delivery result: claimed delivery is required")
	}
	query, args, err := finishDelivery(claimed, outcome)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("record delivery result: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	tag, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("record delivery result: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrStaleClaim
	}
	if err := insertAttempt(ctx, tx, claimed, result); err != nil {
		return err
	}
	if err := s.updateEndpointAfterAttempt(ctx, tx, claimed, result); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("record delivery result: %w", err)
	}
	return nil
}

func (s *QueueStore) updateEndpointAfterAttempt(ctx context.Context, tx pgx.Tx, claimed *Claimed, result Result) error {
	now := s.now().UTC()
	switch {
	case result.FailureKind == FailureNone:
		// Conditional: healthy endpoints with no streak take no row lock.
		_, err := tx.Exec(ctx, `
			UPDATE endpoints
			SET failing_since = NULL,
			    consecutive_failures = 0,
			    updated_at = $2
			WHERE id = $1
			  AND tenant_id = $3
			  AND failing_since IS NOT NULL
		`, claimed.EndpointID, now, claimed.TenantID)
		if err != nil {
			return fmt.Errorf("record delivery result: reset endpoint streak: %w", err)
		}
		return nil
	case result.StatusCode == 410:
		_, err := tx.Exec(ctx, `
			UPDATE endpoints
			SET is_active = false,
			    disabled_reason = 'endpoint_gone',
			    disabled_at = $2,
			    failing_since = COALESCE(failing_since, $2),
			    consecutive_failures = consecutive_failures + 1,
			    updated_at = $2
			WHERE id = $1
			  AND tenant_id = $3
		`, claimed.EndpointID, now, claimed.TenantID)
		if err != nil {
			return fmt.Errorf("record delivery result: disable gone endpoint: %w", err)
		}
		return nil
	case result.FailureKind == FailureEndpointUnavailable:
		// Already inactive or deleted; leave protective fields alone.
		return nil
	default:
		// Thresholds use the injectable clock: streak age is measured as
		// now - COALESCE(failing_since, now), so the first failure never auto-disables.
		cutoff := now.Add(-s.disableAfter)
		_, err := tx.Exec(ctx, `
			UPDATE endpoints
			SET failing_since = COALESCE(failing_since, $2),
			    consecutive_failures = consecutive_failures + 1,
			    is_active = CASE
			        WHEN consecutive_failures + 1 >= $4
			         AND COALESCE(failing_since, $2) <= $5
			        THEN false
			        ELSE is_active
			    END,
			    disabled_reason = CASE
			        WHEN consecutive_failures + 1 >= $4
			         AND COALESCE(failing_since, $2) <= $5
			        THEN 'auto_disabled'
			        ELSE disabled_reason
			    END,
			    disabled_at = CASE
			        WHEN consecutive_failures + 1 >= $4
			         AND COALESCE(failing_since, $2) <= $5
			        THEN $2
			        ELSE disabled_at
			    END,
			    updated_at = $2
			WHERE id = $1
			  AND tenant_id = $3
		`, claimed.EndpointID, now, claimed.TenantID, s.disableMinFailures, cutoff)
		if err != nil {
			return fmt.Errorf("record delivery result: increment endpoint streak: %w", err)
		}
		return nil
	}
}

func finishDelivery(claimed *Claimed, outcome Outcome) (string, []any, error) {
	args := []any{claimed.DeliveryID, claimed.TenantID, claimed.AttemptCount}
	switch outcome.Kind {
	case OutcomeSuccess:
		return `
			UPDATE deliveries
			SET lease_until = NULL,
			    status = 'succeeded',
			    completed_at = now(),
			    updated_at = now()
			WHERE id = $1
			  AND tenant_id = $2
			  AND attempt_count = $3
			  AND status = 'pending'
		`, args, nil
	case OutcomeFailure:
		return `
			UPDATE deliveries
			SET lease_until = NULL,
			    status = 'failed',
			    completed_at = now(),
			    updated_at = now()
			WHERE id = $1
			  AND tenant_id = $2
			  AND attempt_count = $3
			  AND status = 'pending'
		`, args, nil
	case OutcomeRetry:
		if outcome.Delay < 0 {
			return "", nil, fmt.Errorf("record delivery result: retry delay must not be negative")
		}
		args = append(args, outcome.Delay.Milliseconds())
		return `
			UPDATE deliveries
			SET lease_until = NULL,
			    next_attempt_at = now() + ($4 * interval '1 millisecond'),
			    updated_at = now()
			WHERE id = $1
			  AND tenant_id = $2
			  AND attempt_count = $3
			  AND status = 'pending'
		`, args, nil
	default:
		return "", nil, fmt.Errorf("record delivery result: unknown outcome %q", outcome.Kind)
	}
}

func insertAttempt(ctx context.Context, tx pgx.Tx, claimed *Claimed, result Result) error {
	var statusCode *int
	if result.StatusCode != 0 {
		code := result.StatusCode
		statusCode = &code
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO delivery_attempts (
		    delivery_id, tenant_id, attempt_number, status_code, latency_ms,
		    failure_kind, error_text, response_excerpt
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`,
		claimed.DeliveryID,
		claimed.TenantID,
		claimed.AttemptCount,
		statusCode,
		result.Latency.Milliseconds(),
		string(result.FailureKind),
		result.ErrorText,
		result.ResponseExcerpt,
	)
	if err != nil {
		return fmt.Errorf("record delivery attempt: %w", err)
	}
	return nil
}
