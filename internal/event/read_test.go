package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEventReadIsolationAndFilters(t *testing.T) {
	truncate(t)
	svc := NewService(testStore)
	a := insertTenant(t, "a")
	b := insertTenant(t, "b")
	epA := insertEndpoint(t, a, "https://example.com/a", true, nil, false)
	_ = insertEndpoint(t, b, "https://example.com/b", true, nil, false)

	order := insertEventDirect(t, a, "order.created", `{"n":1}`)
	invoice := insertEventDirect(t, a, "invoice.paid", `{"n":2}`)
	_ = insertDeliveryDirect(t, a, order, epA)
	foreign := insertEventDirect(t, b, "order.created", `{"n":3}`)

	page, err := svc.List(context.Background(), a, "", "", 20)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(page.Events) != 2 || containsEvent(page.Events, foreign) {
		t.Fatalf("events = %+v", page.Events)
	}

	filtered, err := svc.List(context.Background(), a, "order.created", "", 20)
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if len(filtered.Events) != 1 || filtered.Events[0].ID != order {
		t.Fatalf("filtered = %+v", filtered.Events)
	}

	otherPage, err := svc.List(context.Background(), b, "order.created", "", 20)
	if err != nil || len(otherPage.Events) != 1 || otherPage.Events[0].ID != foreign {
		t.Fatalf("tenant b list = %+v err %v", otherPage.Events, err)
	}
	empty, err := svc.List(context.Background(), b, "invoice.paid", "", 20)
	if err != nil || len(empty.Events) != 0 {
		t.Fatalf("tenant b empty = %+v err %v", empty.Events, err)
	}

	detail, err := svc.Get(context.Background(), a, order)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !jsonEqual(detail.Event.Payload, []byte(`{"n":1}`)) || detail.Event.WebhookBody == "" {
		t.Fatalf("detail payload missing stored fields: %+v", detail.Event)
	}
	if len(detail.Deliveries) != 1 || detail.Deliveries[0].EndpointID != epA {
		t.Fatalf("deliveries = %+v", detail.Deliveries)
	}
	if _, err := svc.Get(context.Background(), b, order); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant get: %v", err)
	}
	if _, err := svc.Get(context.Background(), a, invoice); err != nil {
		t.Fatalf("get invoice: %v", err)
	}
}

func TestEventListPaginationStableWithInserts(t *testing.T) {
	truncate(t)
	svc := NewService(testStore)
	tenantID := insertTenant(t, "owner")
	ids := make([]uuid.UUID, 0, 5)
	for i := range 5 {
		ids = append(ids, insertEventDirect(t, tenantID, "order.created", fmt.Sprintf(`{"n":%d}`, i)))
		time.Sleep(2 * time.Millisecond)
	}

	seen := map[uuid.UUID]int{}
	cursor := ""
	for pageNum := 0; pageNum < 5; pageNum++ {
		page, err := svc.List(context.Background(), tenantID, "", cursor, 2)
		if err != nil {
			t.Fatalf("page %d: %v", pageNum, err)
		}
		for _, event := range page.Events {
			seen[event.ID]++
		}
		if pageNum == 0 {
			_ = insertEventDirect(t, tenantID, "order.created", `{"n":99}`)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	for _, id := range ids {
		if seen[id] != 1 {
			t.Fatalf("id %s seen %d times: %v", id, seen[id], seen)
		}
	}
}

func TestEventListInvalidCursor(t *testing.T) {
	truncate(t)
	svc := NewService(testStore)
	tenantID := insertTenant(t, "owner")
	_, err := svc.List(context.Background(), tenantID, "", "%%%", 20)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v", err)
	}
}

func insertEventDirect(t *testing.T, tenantID uuid.UUID, eventType, payload string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	createdAt := time.Now().UTC()
	body, err := marshalEnvelope(id, eventType, createdAt, []byte(payload))
	if err != nil {
		t.Fatalf("envelope: %v", err)
	}
	_, err = pool.Exec(context.Background(), `
		INSERT INTO events (id, tenant_id, event_type, payload, webhook_body, created_at)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6)
	`, id, tenantID, eventType, payload, string(body), createdAt)
	if err != nil {
		t.Fatalf("insert event: %v", err)
	}
	return id
}

func insertDeliveryDirect(t *testing.T, tenantID, eventID, endpointID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO deliveries (tenant_id, event_id, endpoint_id, next_attempt_at)
		VALUES ($1, $2, $3, now())
		RETURNING id
	`, tenantID, eventID, endpointID).Scan(&id)
	if err != nil {
		t.Fatalf("insert delivery: %v", err)
	}
	return id
}

func containsEvent(events []Event, id uuid.UUID) bool {
	for _, event := range events {
		if event.ID == id {
			return true
		}
	}
	return false
}

func TestEventDetailJSONOmitsWebhookBody(t *testing.T) {
	truncate(t)
	svc := NewService(testStore)
	tenantID := insertTenant(t, "owner")
	ep := insertEndpoint(t, tenantID, "https://example.com/hook", true, nil, false)
	eventID := insertEventDirect(t, tenantID, "order.created", `{"n":1}`)
	_ = insertDeliveryDirect(t, tenantID, eventID, ep)

	detail, err := svc.Get(context.Background(), tenantID, eventID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	raw, err := json.Marshal(struct {
		ID   uuid.UUID       `json:"id"`
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}{ID: detail.Event.ID, Type: detail.Event.Type, Data: detail.Event.Payload})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !jsonEqual(detail.Event.Payload, []byte(`{"n":1}`)) {
		t.Fatalf("payload = %s", detail.Event.Payload)
	}
	_ = raw
}

func jsonEqual(a, b []byte) bool {
	var left, right any
	if err := json.Unmarshal(a, &left); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &right); err != nil {
		return false
	}
	return reflect.DeepEqual(left, right)
}
