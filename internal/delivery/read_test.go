package delivery

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDeliveryReadIsolationAndFilters(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	a := insertTenantOnly(t, "a")
	b := insertTenantOnly(t, "b")

	epA1 := insertEndpointRaw(t, a, "https://example.com/a1", true, false)
	epA2 := insertEndpointRaw(t, a, "https://example.com/a2", true, false)
	epB := insertEndpointRaw(t, b, "https://example.com/b", true, false)

	eventA1 := insertEventRaw(t, a, "order.created")
	eventA2 := insertEventRaw(t, a, "invoice.paid")
	eventB := insertEventRaw(t, b, "order.created")

	dPending := insertDeliveryRaw(t, a, eventA1, epA1, "pending")
	dFailed := insertDeliveryRaw(t, a, eventA1, epA2, "failed")
	dOtherEvent := insertDeliveryRaw(t, a, eventA2, epA1, "succeeded")
	dForeign := insertDeliveryRaw(t, b, eventB, epB, "pending")

	page, err := svc.List(context.Background(), a, ListFilter{}, "", 20)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(page.Deliveries) != 3 || containsDelivery(page.Deliveries, dForeign) {
		t.Fatalf("list = %+v", idsOf(page.Deliveries))
	}
	byID := map[uuid.UUID]Delivery{}
	for _, d := range page.Deliveries {
		byID[d.ID] = d
	}
	if got := byID[dPending]; got.EventType != "order.created" || got.EndpointURL != "https://example.com/a1" || !got.EndpointActive || got.EndpointDeleted {
		t.Fatalf("enriched pending = %+v", got)
	}
	if got := byID[dOtherEvent]; got.EventType != "invoice.paid" || got.EndpointURL != "https://example.com/a1" {
		t.Fatalf("enriched other event = %+v", got)
	}

	byStatus, err := svc.List(context.Background(), a, ListFilter{Status: "failed"}, "", 20)
	if err != nil || len(byStatus.Deliveries) != 1 || byStatus.Deliveries[0].ID != dFailed {
		t.Fatalf("status filter = %+v err %v", byStatus.Deliveries, err)
	}
	byEndpoint, err := svc.List(context.Background(), a, ListFilter{EndpointID: epA1}, "", 20)
	if err != nil || len(byEndpoint.Deliveries) != 2 {
		t.Fatalf("endpoint filter = %+v err %v", byEndpoint.Deliveries, err)
	}
	byEvent, err := svc.List(context.Background(), a, ListFilter{EventID: eventA1}, "", 20)
	if err != nil || len(byEvent.Deliveries) != 2 {
		t.Fatalf("event filter = %+v err %v", byEvent.Deliveries, err)
	}

	empty, err := svc.List(context.Background(), b, ListFilter{EndpointID: epA1}, "", 20)
	if err != nil || len(empty.Deliveries) != 0 {
		t.Fatalf("cross-tenant filter = %+v err %v", empty.Deliveries, err)
	}
	if _, err := svc.Get(context.Background(), b, dPending); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant get: %v", err)
	}
	_ = dOtherEvent
}

func TestDeliveryListInvalidStatus(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID := insertTenantOnly(t, "owner")
	_, err := svc.List(context.Background(), tenantID, ListFilter{Status: "nope"}, "", 20)
	if !errors.Is(err, ErrInvalidInput) || err.Error() != "status is invalid" {
		t.Fatalf("err = %v", err)
	}
}

func TestDeliveryListPaginationStableWithInserts(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID := insertTenantOnly(t, "owner")
	ep := insertEndpointRaw(t, tenantID, "https://example.com/hook", true, false)
	ids := make([]uuid.UUID, 0, 5)
	for range 5 {
		eventID := insertEventRaw(t, tenantID, "order.created")
		ids = append(ids, insertDeliveryRaw(t, tenantID, eventID, ep, "pending"))
		time.Sleep(2 * time.Millisecond)
	}

	seen := map[uuid.UUID]int{}
	cursor := ""
	for pageNum := 0; pageNum < 5; pageNum++ {
		page, err := svc.List(context.Background(), tenantID, ListFilter{}, cursor, 2)
		if err != nil {
			t.Fatalf("page %d: %v", pageNum, err)
		}
		for _, d := range page.Deliveries {
			seen[d.ID]++
		}
		if pageNum == 0 {
			eventID := insertEventRaw(t, tenantID, "order.created")
			_ = insertDeliveryRaw(t, tenantID, eventID, ep, "pending")
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	for _, id := range ids {
		if seen[id] != 1 {
			t.Fatalf("id %s seen %d times", id, seen[id])
		}
	}
}

func TestDeliveryDetailIncludesAttempts(t *testing.T) {
	truncate(t)
	svc := NewService(NewStore(pool))
	tenantID := insertTenantOnly(t, "owner")
	ep := insertEndpointRaw(t, tenantID, "https://example.com/hook", true, false)
	eventID := insertEventRaw(t, tenantID, "order.created")
	deliveryID := insertDeliveryRaw(t, tenantID, eventID, ep, "failed")
	insertAttemptRaw(t, tenantID, deliveryID, 1, 500, "non_2xx", "status 500", "boom")
	insertAttemptRaw(t, tenantID, deliveryID, 2, 502, "non_2xx", "status 502", "bad")

	detail, err := svc.Get(context.Background(), tenantID, deliveryID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if detail.Delivery.Status != "failed" || len(detail.Attempts) != 2 {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Delivery.EventType != "order.created" || detail.Delivery.EndpointURL != "https://example.com/hook" {
		t.Fatalf("detail enrichment = %+v", detail.Delivery)
	}
	if !detail.Delivery.EndpointActive || detail.Delivery.EndpointDeleted {
		t.Fatalf("detail endpoint flags = %+v", detail.Delivery)
	}
	if detail.Attempts[0].AttemptNumber != 1 || detail.Attempts[1].AttemptNumber != 2 {
		t.Fatalf("attempts = %+v", detail.Attempts)
	}
	if detail.Attempts[0].FailureKind != "non_2xx" || detail.Attempts[0].ResponseExcerpt != "boom" {
		t.Fatalf("attempt0 = %+v", detail.Attempts[0])
	}
	if _, err := svc.Get(context.Background(), insertTenantOnly(t, "other"), deliveryID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant: %v", err)
	}
}

func insertEndpointRaw(t *testing.T, tenantID uuid.UUID, rawURL string, active, deleted bool) uuid.UUID {
	t.Helper()
	var deletedAt *time.Time
	if deleted {
		now := time.Now()
		deletedAt = &now
	}
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO endpoints (tenant_id, url, secret_ciphertext, is_active, deleted_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, tenantID, rawURL, []byte("cipher"), active, deletedAt).Scan(&id)
	if err != nil {
		t.Fatalf("insert endpoint: %v", err)
	}
	return id
}

func insertEventRaw(t *testing.T, tenantID uuid.UUID, eventType string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO events (tenant_id, event_type, payload, webhook_body)
		VALUES ($1, $2, '{}'::jsonb, '{}')
		RETURNING id
	`, tenantID, eventType).Scan(&id)
	if err != nil {
		t.Fatalf("insert event: %v", err)
	}
	return id
}

func insertDeliveryRaw(t *testing.T, tenantID, eventID, endpointID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO deliveries (tenant_id, event_id, endpoint_id, status, next_attempt_at, completed_at)
		VALUES ($1, $2, $3, $4, now(), CASE WHEN $4 = 'pending' THEN NULL ELSE now() END)
		RETURNING id
	`, tenantID, eventID, endpointID, status).Scan(&id)
	if err != nil {
		t.Fatalf("insert delivery: %v", err)
	}
	return id
}

func insertAttemptRaw(t *testing.T, tenantID, deliveryID uuid.UUID, number, statusCode int, kind, errText, excerpt string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO delivery_attempts (
		    delivery_id, tenant_id, attempt_number, status_code, latency_ms,
		    failure_kind, error_text, response_excerpt
		) VALUES ($1, $2, $3, $4, 10, $5, $6, $7)
	`, deliveryID, tenantID, number, statusCode, kind, errText, excerpt)
	if err != nil {
		t.Fatalf("insert attempt: %v", err)
	}
}

func containsDelivery(deliveries []Delivery, id uuid.UUID) bool {
	for _, d := range deliveries {
		if d.ID == id {
			return true
		}
	}
	return false
}

func idsOf(deliveries []Delivery) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(deliveries))
	for _, d := range deliveries {
		ids = append(ids, d.ID)
	}
	return ids
}
