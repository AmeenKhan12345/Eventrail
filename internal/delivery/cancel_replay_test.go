package delivery

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCancelPending(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID, deliveryID, _ := insertOwnedDelivery(t, -time.Second, "https://example.com/hook", true, false)

	if err := svc.Cancel(context.Background(), tenantID, deliveryID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	row := mustDelivery(t, deliveryID)
	if row.status != "cancelled" || row.lease != nil || row.completed == nil {
		t.Fatalf("delivery = %+v", row)
	}
}

func TestCancelSucceededConflict(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID, deliveryID, _ := insertOwnedDelivery(t, -time.Second, "https://example.com/hook", true, false)
	if _, err := pool.Exec(context.Background(), `
		UPDATE deliveries SET status = 'succeeded', completed_at = now() WHERE id = $1
	`, deliveryID); err != nil {
		t.Fatalf("mark succeeded: %v", err)
	}

	err := svc.Cancel(context.Background(), tenantID, deliveryID)
	if !errors.Is(err, ErrConflict) || err.Error() != "delivery is not pending" {
		t.Fatalf("err = %v", err)
	}
}

func TestCancelCrossTenantNotFound(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	_, deliveryID, _ := insertOwnedDelivery(t, -time.Second, "https://example.com/hook", true, false)
	other := insertTenantOnly(t, "other")

	err := svc.Cancel(context.Background(), other, deliveryID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if mustDelivery(t, deliveryID).status != "pending" {
		t.Fatal("cross-tenant cancel changed the row")
	}
}

func TestCancelledDeliveryIsNeverClaimed(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID, deliveryID, _ := insertOwnedDelivery(t, -time.Second, "https://example.com/hook", true, false)
	if err := svc.Cancel(context.Background(), tenantID, deliveryID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	claimed, err := testQueue.Claim(context.Background(), time.Minute)
	if err != nil || claimed != nil {
		t.Fatalf("claimed = %+v, err = %v", claimed, err)
	}
}

func TestCancelWhileClaimedMakesRecordResultStale(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID, deliveryID, _ := insertOwnedDelivery(t, -time.Second, "https://example.com/hook", true, false)

	claimed, err := testQueue.Claim(context.Background(), time.Minute)
	if err != nil || claimed == nil || claimed.DeliveryID != deliveryID {
		t.Fatalf("Claim: %+v err %v", claimed, err)
	}
	if err := svc.Cancel(context.Background(), tenantID, deliveryID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	err = testQueue.RecordResult(context.Background(), claimed, Result{FailureKind: FailureNone, StatusCode: 200}, Outcome{Kind: OutcomeSuccess})
	if !errors.Is(err, ErrStaleClaim) {
		t.Fatalf("err = %v, want ErrStaleClaim", err)
	}
	row := mustDelivery(t, deliveryID)
	if row.status != "cancelled" || countAttempts(t, deliveryID) != 0 {
		t.Fatalf("delivery = %+v attempts %d", row, countAttempts(t, deliveryID))
	}
}

func TestReplayFailedGetsEightMoreAttempts(t *testing.T) {
	truncate(t)
	box, secret := newBox(t)
	var got inbox
	server := httptest.NewServer(got.handler(http.StatusInternalServerError))
	defer server.Close()

	tenantID, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 1, true, false)
	id := ids[0]
	svc := NewService(NewStore(pool))
	runWorker(t, newTestWorker(t, box, 1, 0))

	waitUntilFailed(t, id)
	if countAttempts(t, id) != 8 {
		t.Fatalf("first run attempts = %d", countAttempts(t, id))
	}

	if err := svc.Replay(context.Background(), tenantID, id); err != nil {
		t.Fatalf("Replay: %v", err)
	}
	row := mustDelivery(t, id)
	if row.status != "pending" || row.attemptsBase != 8 || row.attemptCount != 8 || row.completed != nil {
		t.Fatalf("after replay: %+v", row)
	}

	waitUntilFailed(t, id)
	numbers := attemptNumbers(t, id)
	if len(numbers) != 16 {
		t.Fatalf("attempt numbers = %v", numbers)
	}
	for i, n := range numbers {
		if n != i+1 {
			t.Fatalf("attempt numbers = %v", numbers)
		}
	}
	if mustDelivery(t, id).status != "failed" {
		t.Fatalf("status = %s", mustDelivery(t, id).status)
	}
	if len(got.snapshot()) != 16 {
		t.Fatalf("receiver calls = %d", len(got.snapshot()))
	}
}

func TestReplayPendingConflict(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID, deliveryID, _ := insertOwnedDelivery(t, -time.Second, "https://example.com/hook", true, false)

	err := svc.Replay(context.Background(), tenantID, deliveryID)
	if !errors.Is(err, ErrConflict) || err.Error() != "delivery is pending" {
		t.Fatalf("err = %v", err)
	}
}

func TestReplayUnavailableEndpoint(t *testing.T) {
	tests := []struct {
		name    string
		active  bool
		deleted bool
		wantMsg string
	}{
		{name: "deleted", active: true, deleted: true, wantMsg: "endpoint is deleted"},
		{name: "inactive", active: false, deleted: false, wantMsg: "endpoint is not active"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncate(t)
			svc := NewService(NewStore(pool))
			tenantID, deliveryID, endpointID := insertOwnedDelivery(t, -time.Second, "https://example.com/hook", true, false)
			if _, err := pool.Exec(context.Background(), `
				UPDATE deliveries SET status = 'failed', completed_at = now() WHERE id = $1
			`, deliveryID); err != nil {
				t.Fatalf("mark failed: %v", err)
			}
			if tt.deleted {
				if _, err := pool.Exec(context.Background(), `UPDATE endpoints SET deleted_at = now() WHERE id = $1`, endpointID); err != nil {
					t.Fatalf("delete endpoint: %v", err)
				}
			}
			if !tt.active {
				if _, err := pool.Exec(context.Background(), `UPDATE endpoints SET is_active = false WHERE id = $1`, endpointID); err != nil {
					t.Fatalf("deactivate endpoint: %v", err)
				}
			}

			err := svc.Replay(context.Background(), tenantID, deliveryID)
			if !errors.Is(err, ErrConflict) || err.Error() != tt.wantMsg {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestReplayUsesCurrentEndpointURL(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID, deliveryID, endpointID := insertOwnedDelivery(t, -time.Second, "https://example.com/old", true, false)
	if _, err := pool.Exec(context.Background(), `
		UPDATE deliveries SET status = 'failed', completed_at = now(), attempt_count = 3 WHERE id = $1
	`, deliveryID); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		UPDATE endpoints SET url = 'https://example.com/new' WHERE id = $1
	`, endpointID); err != nil {
		t.Fatalf("update url: %v", err)
	}

	if err := svc.Replay(context.Background(), tenantID, deliveryID); err != nil {
		t.Fatalf("Replay: %v", err)
	}
	claimed, err := testQueue.Claim(context.Background(), time.Minute)
	if err != nil || claimed == nil {
		t.Fatalf("Claim: %+v err %v", claimed, err)
	}
	if claimed.URL != "https://example.com/new" || claimed.AttemptsBase != 3 || claimed.AttemptCount != 4 {
		t.Fatalf("claimed = %+v", claimed)
	}
}

func insertTenantOnly(t *testing.T, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO tenants (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	return id
}

func insertOwnedDelivery(t *testing.T, dueIn time.Duration, rawURL string, active, deleted bool) (tenantID, deliveryID, endpointID uuid.UUID) {
	t.Helper()
	tenantID = insertTenantOnly(t, "owner")
	var eventID uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO events (tenant_id, event_type, payload, webhook_body)
		VALUES ($1, 'order.created', '{"n":1}'::jsonb, '{"n":1}')
		RETURNING id
	`, tenantID).Scan(&eventID); err != nil {
		t.Fatalf("insert event: %v", err)
	}
	var deletedAt *time.Time
	if deleted {
		now := time.Now()
		deletedAt = &now
	}
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO endpoints (tenant_id, url, secret_ciphertext, is_active, deleted_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, tenantID, rawURL, []byte("cipher"), active, deletedAt).Scan(&endpointID); err != nil {
		t.Fatalf("insert endpoint: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO deliveries (tenant_id, event_id, endpoint_id, next_attempt_at)
		VALUES ($1, $2, $3, now() + ($4 * interval '1 millisecond'))
		RETURNING id
	`, tenantID, eventID, endpointID, dueIn.Milliseconds()).Scan(&deliveryID); err != nil {
		t.Fatalf("insert delivery: %v", err)
	}
	return tenantID, deliveryID, endpointID
}

func waitUntilFailed(t *testing.T, id uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if mustDelivery(t, id).status == "failed" {
			return
		}
		if _, err := pool.Exec(context.Background(), `
			UPDATE deliveries
			SET next_attempt_at = now()
			WHERE id = $1 AND status = 'pending' AND lease_until IS NULL
		`, id); err != nil {
			t.Fatalf("make due: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("delivery %s did not fail", id)
}

func attemptNumbers(t *testing.T, deliveryID uuid.UUID) []int {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT attempt_number
		FROM delivery_attempts
		WHERE delivery_id = $1
		ORDER BY attempt_number
	`, deliveryID)
	if err != nil {
		t.Fatalf("attempt numbers: %v", err)
	}
	defer rows.Close()
	var numbers []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("scan: %v", err)
		}
		numbers = append(numbers, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return numbers
}
