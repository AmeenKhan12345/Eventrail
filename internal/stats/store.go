package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs tenant-scoped stats SQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool. The caller owns the pool and closes it.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Summary loads the tenant summary for [since, until).
func (s *Store) Summary(ctx context.Context, tenantID uuid.UUID, since, until time.Time) (Summary, error) {
	var out Summary
	out.DeliveriesByStatus = map[string]int64{
		"pending":   0,
		"succeeded": 0,
		"failed":    0,
		"cancelled": 0,
	}

	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::bigint
		FROM events
		WHERE tenant_id = $1
		  AND created_at >= $2
		  AND created_at < $3
	`, tenantID, since, until).Scan(&out.EventsReceived)
	if err != nil {
		return Summary{}, fmt.Errorf("stats summary events: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT status, COUNT(*)::bigint
		FROM deliveries
		WHERE tenant_id = $1
		  AND created_at >= $2
		  AND created_at < $3
		GROUP BY status
	`, tenantID, since, until)
	if err != nil {
		return Summary{}, fmt.Errorf("stats summary deliveries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			return Summary{}, fmt.Errorf("stats summary deliveries: %w", err)
		}
		out.DeliveriesByStatus[status] = n
	}
	if err := rows.Err(); err != nil {
		return Summary{}, fmt.Errorf("stats summary deliveries: %w", err)
	}

	err = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE is_active)::bigint,
			COUNT(*) FILTER (WHERE NOT is_active)::bigint
		FROM endpoints
		WHERE tenant_id = $1
		  AND deleted_at IS NULL
	`, tenantID).Scan(&out.EndpointsActive, &out.EndpointsDisabled)
	if err != nil {
		return Summary{}, fmt.Errorf("stats summary endpoints: %w", err)
	}

	err = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::bigint
		FROM deliveries
		WHERE tenant_id = $1
		  AND status = 'pending'
	`, tenantID).Scan(&out.PendingBacklog)
	if err != nil {
		return Summary{}, fmt.Errorf("stats summary backlog: %w", err)
	}

	succeeded := out.DeliveriesByStatus["succeeded"]
	failed := out.DeliveriesByStatus["failed"]
	if succeeded+failed > 0 {
		rate := float64(succeeded) / float64(succeeded+failed)
		out.DeliverySuccessRate = &rate
	}
	return out, nil
}

type rawBucket struct {
	Bucket    time.Time
	Attempts  int64
	Successes int64
	P50       float64
	P95       float64
}

// DeliveryBucketStats returns per-bucket attempt aggregates without failure maps.
func (s *Store) DeliveryBucketStats(ctx context.Context, tenantID uuid.UUID, since, until time.Time, bucket Bucket) ([]rawBucket, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			(date_trunc($4, timezone('UTC', created_at)) AT TIME ZONE 'UTC') AS bucket,
			COUNT(*)::bigint AS attempts,
			COUNT(*) FILTER (WHERE failure_kind = 'none')::bigint AS successes,
			COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY latency_ms), 0)::float8 AS p50,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms), 0)::float8 AS p95
		FROM delivery_attempts
		WHERE tenant_id = $1
		  AND created_at >= $2
		  AND created_at < $3
		GROUP BY 1
		ORDER BY 1
	`, tenantID, since, until, string(bucket))
	if err != nil {
		return nil, fmt.Errorf("stats delivery buckets: %w", err)
	}
	defer rows.Close()

	var out []rawBucket
	for rows.Next() {
		var b rawBucket
		if err := rows.Scan(&b.Bucket, &b.Attempts, &b.Successes, &b.P50, &b.P95); err != nil {
			return nil, fmt.Errorf("stats delivery buckets: %w", err)
		}
		b.Bucket = b.Bucket.UTC()
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("stats delivery buckets: %w", err)
	}
	return out, nil
}

// DeliveryBucketFailureKinds returns failure_kind counts per bucket.
func (s *Store) DeliveryBucketFailureKinds(ctx context.Context, tenantID uuid.UUID, since, until time.Time, bucket Bucket) (map[time.Time]map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			(date_trunc($4, timezone('UTC', created_at)) AT TIME ZONE 'UTC') AS bucket,
			failure_kind,
			COUNT(*)::bigint
		FROM delivery_attempts
		WHERE tenant_id = $1
		  AND created_at >= $2
		  AND created_at < $3
		GROUP BY 1, 2
	`, tenantID, since, until, string(bucket))
	if err != nil {
		return nil, fmt.Errorf("stats delivery failure kinds: %w", err)
	}
	defer rows.Close()

	out := map[time.Time]map[string]int64{}
	for rows.Next() {
		var bucketAt time.Time
		var kind string
		var n int64
		if err := rows.Scan(&bucketAt, &kind, &n); err != nil {
			return nil, fmt.Errorf("stats delivery failure kinds: %w", err)
		}
		bucketAt = bucketAt.UTC()
		if out[bucketAt] == nil {
			out[bucketAt] = map[string]int64{}
		}
		out[bucketAt][kind] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("stats delivery failure kinds: %w", err)
	}
	return out, nil
}

// EndpointStats returns per-endpoint attempt stats in the window.
func (s *Store) EndpointStats(ctx context.Context, tenantID uuid.UUID, since, until time.Time) ([]EndpointStat, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			e.id,
			e.url,
			e.is_active,
			e.disabled_reason,
			e.failing_since,
			e.consecutive_failures::bigint,
			COALESCE(COUNT(a.id), 0)::bigint AS attempts,
			COALESCE(COUNT(a.id) FILTER (WHERE a.failure_kind = 'none'), 0)::bigint AS successes,
			MAX(a.created_at) FILTER (WHERE a.failure_kind = 'none') AS last_success_at,
			MAX(a.created_at) FILTER (WHERE a.failure_kind IS NOT NULL AND a.failure_kind <> 'none') AS last_failure_at,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY a.latency_ms), 0)::float8 AS p95
		FROM endpoints AS e
		LEFT JOIN deliveries AS d
		  ON d.endpoint_id = e.id
		 AND d.tenant_id = e.tenant_id
		LEFT JOIN delivery_attempts AS a
		  ON a.delivery_id = d.id
		 AND a.tenant_id = e.tenant_id
		 AND a.created_at >= $2
		 AND a.created_at < $3
		WHERE e.tenant_id = $1
		  AND e.deleted_at IS NULL
		GROUP BY e.id, e.url, e.is_active, e.disabled_reason, e.failing_since, e.consecutive_failures
		ORDER BY e.created_at DESC, e.id DESC
	`, tenantID, since, until)
	if err != nil {
		return nil, fmt.Errorf("stats endpoints: %w", err)
	}
	defer rows.Close()

	var out []EndpointStat
	for rows.Next() {
		var st EndpointStat
		if err := rows.Scan(
			&st.EndpointID,
			&st.URL,
			&st.IsActive,
			&st.DisabledReason,
			&st.FailingSince,
			&st.ConsecutiveFailures,
			&st.Attempts,
			&st.Successes,
			&st.LastSuccessAt,
			&st.LastFailureAt,
			&st.P95LatencyMS,
		); err != nil {
			return nil, fmt.Errorf("stats endpoints: %w", err)
		}
		if st.Attempts > 0 {
			rate := float64(st.Successes) / float64(st.Attempts)
			st.SuccessRate = &rate
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("stats endpoints: %w", err)
	}
	if out == nil {
		out = []EndpointStat{}
	}
	return out, nil
}
