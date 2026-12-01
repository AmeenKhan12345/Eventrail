package endpoint

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestManualDisableAndReenable(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	tenantID := insertTenant(t, "owner")
	created := createEndpoint(t, tenantID, "https://example.com/hook", "")

	off := false
	disabled, err := testStore.Update(ctx, tenantID, created.ID, nil, nil, &off, nil)
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if disabled.IsActive || disabled.DisabledReason == nil || *disabled.DisabledReason != "manual" || disabled.DisabledAt == nil {
		t.Fatalf("disabled = %+v", disabled)
	}

	_, err = pool.Exec(ctx, `
		UPDATE endpoints
		SET failing_since = now() - interval '1 hour', consecutive_failures = 7
		WHERE id = $1
	`, created.ID)
	if err != nil {
		t.Fatalf("seed streak: %v", err)
	}
	streak, err := testStore.Get(ctx, tenantID, created.ID)
	if err != nil {
		t.Fatalf("Get streak: %v", err)
	}
	if streak.ConsecutiveFailures != 7 || streak.FailingSince == nil {
		t.Fatalf("exposed streak = consecutive=%d failing_since=%v", streak.ConsecutiveFailures, streak.FailingSince)
	}

	on := true
	enabled, err := testStore.Update(ctx, tenantID, created.ID, nil, nil, &on, nil)
	if err != nil {
		t.Fatalf("enable: %v", err)
	}
	if !enabled.IsActive || enabled.DisabledReason != nil || enabled.DisabledAt != nil {
		t.Fatalf("enabled = %+v", enabled)
	}
	if enabled.ConsecutiveFailures != 0 || enabled.FailingSince != nil {
		t.Fatalf("cleared streak = consecutive=%d failing_since=%v", enabled.ConsecutiveFailures, enabled.FailingSince)
	}
}

func TestReplayFailed(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	a := insertTenant(t, "a")
	b := insertTenant(t, "b")
	epA := createEndpoint(t, a, "https://a.example/hook", "")
	epA2 := createEndpoint(t, a, "https://a.example/other", "")
	epB := createEndpoint(t, b, "https://b.example/hook", "")

	for i := 0; i < 3; i++ {
		insertFailedDelivery(t, a, epA.ID, time.Now().Add(-time.Duration(3-i)*time.Hour))
	}
	insertFailedDelivery(t, a, epA2.ID, time.Now().Add(-time.Hour))
	insertFailedDelivery(t, b, epB.ID, time.Now().Add(-time.Hour))
	insertPendingDelivery(t, a, epA.ID)

	out, err := testStore.ReplayFailed(ctx, a, epA.ID)
	if err != nil {
		t.Fatalf("ReplayFailed: %v", err)
	}
	if out.Replayed != 3 || out.HasMore {
		t.Fatalf("out = %+v", out)
	}
	if countStatus(t, a, epA.ID, "failed") != 0 || countStatus(t, a, epA.ID, "pending") != 4 {
		t.Fatalf("epA failed=%d pending=%d", countStatus(t, a, epA.ID, "failed"), countStatus(t, a, epA.ID, "pending"))
	}
	if countStatus(t, a, epA2.ID, "failed") != 1 {
		t.Fatal("other endpoint deliveries were replayed")
	}
	if countStatus(t, b, epB.ID, "failed") != 1 {
		t.Fatal("tenant B deliveries were replayed")
	}
}

func TestReplayFailedHasMoreAndLimit(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	tenantID := insertTenant(t, "owner")
	ep := createEndpoint(t, tenantID, "https://example.com/hook", "")
	for i := 0; i < replayFailedLimit+5; i++ {
		insertFailedDelivery(t, tenantID, ep.ID, time.Now().Add(-time.Duration(i)*time.Second))
	}
	out, err := testStore.ReplayFailed(ctx, tenantID, ep.ID)
	if err != nil {
		t.Fatalf("ReplayFailed: %v", err)
	}
	if out.Replayed != replayFailedLimit || !out.HasMore {
		t.Fatalf("out = %+v", out)
	}
	if countStatus(t, tenantID, ep.ID, "failed") != 5 {
		t.Fatalf("remaining failed = %d", countStatus(t, tenantID, ep.ID, "failed"))
	}
}

func TestReplayFailedIsolationAndConflicts(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	a := insertTenant(t, "a")
	b := insertTenant(t, "b")
	ep := createEndpoint(t, a, "https://a.example/hook", "")

	_, err := testStore.ReplayFailed(ctx, b, ep.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross tenant err = %v", err)
	}

	off := false
	if _, err := testStore.Update(ctx, a, ep.ID, nil, nil, &off, nil); err != nil {
		t.Fatalf("disable: %v", err)
	}
	_, err = testStore.ReplayFailed(ctx, a, ep.ID)
	if !errors.Is(err, ErrConflict) || err.Error() != "endpoint is disabled" {
		t.Fatalf("disabled err = %v", err)
	}

	on := true
	if _, err := testStore.Update(ctx, a, ep.ID, nil, nil, &on, nil); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if err := testStore.SoftDelete(ctx, a, ep.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err = testStore.ReplayFailed(ctx, a, ep.ID)
	if !errors.Is(err, ErrConflict) || err.Error() != "endpoint is deleted" {
		t.Fatalf("deleted err = %v", err)
	}
}

func insertFailedDelivery(t *testing.T, tenantID, endpointID uuid.UUID, completedAt time.Time) uuid.UUID {
	t.Helper()
	var eventID uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO events (tenant_id, event_type, payload, webhook_body)
		VALUES ($1, 'order.created', '{}'::jsonb, '{}')
		RETURNING id
	`, tenantID).Scan(&eventID)
	if err != nil {
		t.Fatalf("event: %v", err)
	}
	var id uuid.UUID
	err = pool.QueryRow(context.Background(), `
		INSERT INTO deliveries (
		  tenant_id, event_id, endpoint_id, status, attempt_count, next_attempt_at, completed_at, created_at
		) VALUES ($1, $2, $3, 'failed', 3, $4, $4, $4)
		RETURNING id
	`, tenantID, eventID, endpointID, completedAt).Scan(&id)
	if err != nil {
		t.Fatalf("failed delivery: %v", err)
	}
	return id
}

func insertPendingDelivery(t *testing.T, tenantID, endpointID uuid.UUID) uuid.UUID {
	t.Helper()
	var eventID uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO events (tenant_id, event_type, payload, webhook_body)
		VALUES ($1, 'order.created', '{}'::jsonb, '{}')
		RETURNING id
	`, tenantID).Scan(&eventID)
	if err != nil {
		t.Fatalf("event: %v", err)
	}
	var id uuid.UUID
	err = pool.QueryRow(context.Background(), `
		INSERT INTO deliveries (tenant_id, event_id, endpoint_id, status, next_attempt_at)
		VALUES ($1, $2, $3, 'pending', now())
		RETURNING id
	`, tenantID, eventID, endpointID).Scan(&id)
	if err != nil {
		t.Fatalf("pending delivery: %v", err)
	}
	return id
}

func countStatus(t *testing.T, tenantID, endpointID uuid.UUID, status string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM deliveries
		WHERE tenant_id = $1 AND endpoint_id = $2 AND status = $3
	`, tenantID, endpointID, status).Scan(&n)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}
