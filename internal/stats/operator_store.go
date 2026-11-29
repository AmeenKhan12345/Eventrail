package stats

import (
	"context"
	"fmt"
	"time"
)

// Queue loads the global delivery queue snapshot.
// These queries intentionally read every tenant.
func (s *Store) Queue(ctx context.Context) (QueueStats, error) {
	var out QueueStats
	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (
				WHERE status = 'pending'
				  AND next_attempt_at <= now()
				  AND (lease_until IS NULL OR lease_until <= now())
			)::bigint AS pending_due,
			COUNT(*) FILTER (
				WHERE lease_until IS NOT NULL AND lease_until > now()
			)::bigint AS in_flight,
			COUNT(*) FILTER (
				WHERE status = 'pending' AND next_attempt_at > now()
			)::bigint AS pending_scheduled,
			EXTRACT(EPOCH FROM (now() - MIN(next_attempt_at) FILTER (
				WHERE status = 'pending'
				  AND next_attempt_at <= now()
				  AND (lease_until IS NULL OR lease_until <= now())
			)))::float8 AS oldest_due_age_seconds,
			COUNT(*) FILTER (
				WHERE status = 'failed'
				  AND completed_at IS NOT NULL
				  AND completed_at >= now() - interval '24 hours'
			)::bigint AS failed_last_24h
		FROM deliveries
	`).Scan(
		&out.PendingDue,
		&out.InFlight,
		&out.PendingScheduled,
		&out.OldestDueAgeSeconds,
		&out.FailedLast24h,
	)
	if err != nil {
		return QueueStats{}, fmt.Errorf("operator queue deliveries: %w", err)
	}

	err = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::bigint
		FROM delivery_attempts
		WHERE created_at >= now() - interval '5 minutes'
	`).Scan(&out.AttemptsLast5m)
	if err != nil {
		return QueueStats{}, fmt.Errorf("operator queue attempts: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT tenant_id, COUNT(*)::bigint AS due_count
		FROM deliveries
		WHERE status = 'pending'
		  AND next_attempt_at <= now()
		  AND (lease_until IS NULL OR lease_until <= now())
		GROUP BY tenant_id
		ORDER BY due_count DESC, tenant_id
		LIMIT 10
	`)
	if err != nil {
		return QueueStats{}, fmt.Errorf("operator queue top tenants: %w", err)
	}
	defer rows.Close()

	out.TopTenantsByDue = []TenantBacklog{}
	for rows.Next() {
		var row TenantBacklog
		if err := rows.Scan(&row.TenantID, &row.DueCount); err != nil {
			return QueueStats{}, fmt.Errorf("operator queue top tenants: %w", err)
		}
		out.TopTenantsByDue = append(out.TopTenantsByDue, row)
	}
	if err := rows.Err(); err != nil {
		return QueueStats{}, fmt.Errorf("operator queue top tenants: %w", err)
	}
	return out, nil
}

// OperatorSummary loads platform-wide summary stats for [since, until).
// These queries intentionally read every tenant.
func (s *Store) OperatorSummary(ctx context.Context, since, until time.Time) (OperatorSummary, error) {
	var out OperatorSummary
	out.DeliveriesByStatus = map[string]int64{
		"pending":   0,
		"succeeded": 0,
		"failed":    0,
		"cancelled": 0,
	}

	err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::bigint FROM tenants`).Scan(&out.TenantCount)
	if err != nil {
		return OperatorSummary{}, fmt.Errorf("operator summary tenants: %w", err)
	}

	err = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::bigint
		FROM events
		WHERE created_at >= $1 AND created_at < $2
	`, since, until).Scan(&out.EventsReceived)
	if err != nil {
		return OperatorSummary{}, fmt.Errorf("operator summary events: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT status, COUNT(*)::bigint
		FROM deliveries
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY status
	`, since, until)
	if err != nil {
		return OperatorSummary{}, fmt.Errorf("operator summary deliveries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			return OperatorSummary{}, fmt.Errorf("operator summary deliveries: %w", err)
		}
		out.DeliveriesByStatus[status] = n
	}
	if err := rows.Err(); err != nil {
		return OperatorSummary{}, fmt.Errorf("operator summary deliveries: %w", err)
	}

	succeeded := out.DeliveriesByStatus["succeeded"]
	failed := out.DeliveriesByStatus["failed"]
	if succeeded+failed > 0 {
		rate := float64(succeeded) / float64(succeeded+failed)
		out.DeliverySuccessRate = &rate
	}
	return out, nil
}
