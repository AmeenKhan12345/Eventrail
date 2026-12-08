package stats

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/platform/postgres"
)

var (
	testStore *Store
	pool      *pgxpool.Pool
)

func TestMain(m *testing.M) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("TEST_DATABASE_URL is required")
	}
	root, err := moduleRoot()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		log.Fatal(err)
	}
	if err := os.Setenv("RUN_MIGRATIONS", "true"); err != nil {
		log.Fatal(err)
	}
	if err := postgres.RunMigrations(databaseURL); err != nil {
		log.Fatal(err)
	}
	pool, err = postgres.NewPool(context.Background(), databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	testStore = NewStore(pool)
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func TestSummaryExactNumbersAndIsolation(t *testing.T) {
	truncate(t)
	fixed := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	svc := NewService(testStore)
	svc.now = func() time.Time { return fixed }

	a := insertTenant(t, "a")
	b := insertTenant(t, "b")
	epActive := insertEndpoint(t, a, "https://a.example/hook", true, false)
	epDisabled := insertEndpoint(t, a, "https://a.example/off", false, false)
	_ = insertEndpoint(t, a, "https://a.example/gone", true, true)
	_ = insertEndpoint(t, b, "https://b.example/hook", true, false)

	insertEventAt(t, a, fixed.Add(-2*time.Hour))
	insertEventAt(t, a, fixed.Add(-1*time.Hour))
	insertEventAt(t, b, fixed.Add(-30*time.Minute))

	insertDeliveryAt(t, a, epActive, "succeeded", fixed.Add(-3*time.Hour))
	insertDeliveryAt(t, a, epActive, "failed", fixed.Add(-2*time.Hour))
	insertDeliveryAt(t, a, epDisabled, "pending", fixed.Add(-1*time.Hour))
	insertDeliveryAt(t, a, epActive, "cancelled", fixed.Add(-30*time.Minute))
	insertDeliveryAt(t, a, epActive, "pending", fixed.Add(-48*time.Hour))
	insertDeliveryAt(t, b, insertEndpoint(t, b, "https://b.example/2", true, false), "succeeded", fixed.Add(-1*time.Hour))

	out, err := svc.Summary(context.Background(), a, "24h")
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	// 2 standalone events + 4 in-window delivery inserts (each creates an event).
	if out.EventsReceived != 6 {
		t.Fatalf("events = %d", out.EventsReceived)
	}
	if out.DeliveriesByStatus["succeeded"] != 1 || out.DeliveriesByStatus["failed"] != 1 || out.DeliveriesByStatus["pending"] != 1 || out.DeliveriesByStatus["cancelled"] != 1 {
		t.Fatalf("by status = %+v", out.DeliveriesByStatus)
	}
	if out.DeliverySuccessRate == nil || *out.DeliverySuccessRate != 0.5 {
		t.Fatalf("rate = %v", out.DeliverySuccessRate)
	}
	if out.EndpointsActive != 1 || out.EndpointsDisabled != 1 {
		t.Fatalf("endpoints active=%d disabled=%d", out.EndpointsActive, out.EndpointsDisabled)
	}
	if out.PendingBacklog != 2 {
		t.Fatalf("backlog = %d", out.PendingBacklog)
	}

	bOut, err := svc.Summary(context.Background(), b, "24h")
	if err != nil {
		t.Fatalf("B Summary: %v", err)
	}
	// 1 standalone event + 1 delivery-created event; no pending backlog.
	if bOut.EventsReceived != 2 || bOut.DeliveriesByStatus["succeeded"] != 1 || bOut.PendingBacklog != 0 {
		t.Fatalf("tenant B leaked: %+v", bOut)
	}
}

func TestSummaryEmptyTenant(t *testing.T) {
	truncate(t)
	svc := NewService(testStore)
	tenantID := insertTenant(t, "empty")
	out, err := svc.Summary(context.Background(), tenantID, "")
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if out.Window != Window24h || out.EventsReceived != 0 || out.PendingBacklog != 0 {
		t.Fatalf("out = %+v", out)
	}
	if out.DeliverySuccessRate != nil {
		t.Fatalf("rate = %v, want null", out.DeliverySuccessRate)
	}
	for _, status := range []string{"pending", "succeeded", "failed", "cancelled"} {
		if out.DeliveriesByStatus[status] != 0 {
			t.Fatalf("status %s = %d", status, out.DeliveriesByStatus[status])
		}
	}
}

func TestInvalidWindow(t *testing.T) {
	truncate(t)
	svc := NewService(testStore)
	_, err := svc.Summary(context.Background(), insertTenant(t, "t"), "2h")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeliverySeriesPercentilesAndEmptyBuckets(t *testing.T) {
	truncate(t)
	fixed := time.Date(2024, 6, 15, 12, 30, 0, 0, time.UTC)
	svc := NewService(testStore)
	svc.now = func() time.Time { return fixed }

	tenantID := insertTenant(t, "owner")
	ep := insertEndpoint(t, tenantID, "https://example.com/hook", true, false)
	deliveryID := insertDeliveryAt(t, tenantID, ep, "failed", fixed.Add(-2*time.Hour))

	hour := fixed.Add(-2 * time.Hour).UTC().Truncate(time.Hour)
	for _, latency := range []int{10, 20, 30, 40, 50} {
		kind := "non_2xx"
		if latency == 10 {
			kind = "none"
		}
		insertAttemptAt(t, tenantID, deliveryID, hour.Add(10*time.Minute), latency, kind)
	}

	series, err := svc.DeliverySeries(context.Background(), tenantID, "24h", "hour")
	if err != nil {
		t.Fatalf("DeliverySeries: %v", err)
	}
	if series.Bucket != BucketHour || len(series.Buckets) < 2 {
		t.Fatalf("series = %+v", series)
	}

	var hot *DeliveryBucket
	var emptyCount int
	for i := range series.Buckets {
		b := &series.Buckets[i]
		if b.Attempts == 0 {
			emptyCount++
			if b.Successes != 0 || b.P50LatencyMS != 0 || b.P95LatencyMS != 0 || len(b.FailureKinds) != 0 {
				t.Fatalf("empty bucket not zeroed: %+v", b)
			}
		}
		if b.Bucket.Equal(hour) {
			hot = b
		}
	}
	if emptyCount == 0 {
		t.Fatal("expected empty buckets to be filled")
	}
	if hot == nil || hot.Attempts != 5 || hot.Successes != 1 {
		t.Fatalf("hot bucket = %+v", hot)
	}
	if hot.P50LatencyMS != 30 || hot.P95LatencyMS != 48 {
		t.Fatalf("percentiles p50=%v p95=%v", hot.P50LatencyMS, hot.P95LatencyMS)
	}
	if hot.FailureKinds["none"] != 1 || hot.FailureKinds["non_2xx"] != 4 {
		t.Fatalf("kinds = %+v", hot.FailureKinds)
	}
}

func TestEndpointStatsZerosAndIsolation(t *testing.T) {
	truncate(t)
	fixed := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	svc := NewService(testStore)
	svc.now = func() time.Time { return fixed }

	a := insertTenant(t, "a")
	b := insertTenant(t, "b")
	epA := insertEndpoint(t, a, "https://a.example/hook", true, false)
	epQuiet := insertEndpoint(t, a, "https://a.example/quiet", true, false)
	epB := insertEndpoint(t, b, "https://b.example/hook", true, false)

	dA := insertDeliveryAt(t, a, epA, "succeeded", fixed.Add(-time.Hour))
	insertAttemptAt(t, a, dA, fixed.Add(-30*time.Minute), 100, "none")
	insertAttemptAt(t, a, dA, fixed.Add(-20*time.Minute), 200, "timeout")
	dB := insertDeliveryAt(t, b, epB, "succeeded", fixed.Add(-time.Hour))
	insertAttemptAt(t, b, dB, fixed.Add(-10*time.Minute), 50, "none")

	out, err := svc.Endpoints(context.Background(), a, "24h")
	if err != nil {
		t.Fatalf("Endpoints: %v", err)
	}
	if len(out.Endpoints) != 2 {
		t.Fatalf("endpoints = %+v", out.Endpoints)
	}
	var hot, quiet *EndpointStat
	for i := range out.Endpoints {
		switch out.Endpoints[i].EndpointID {
		case epA:
			hot = &out.Endpoints[i]
		case epQuiet:
			quiet = &out.Endpoints[i]
		case epB:
			t.Fatal("tenant B endpoint leaked")
		}
	}
	if hot == nil || quiet == nil {
		t.Fatalf("missing rows: %+v", out.Endpoints)
	}
	if hot.Attempts != 2 || hot.Successes != 1 || hot.SuccessRate == nil || *hot.SuccessRate != 0.5 {
		t.Fatalf("hot = %+v", hot)
	}
	if hot.LastSuccessAt == nil || hot.LastFailureAt == nil || hot.P95LatencyMS != 195 {
		t.Fatalf("hot times/p95 = %+v", hot)
	}
	if quiet.Attempts != 0 || quiet.SuccessRate != nil || quiet.P95LatencyMS != 0 {
		t.Fatalf("quiet = %+v", quiet)
	}
}

func TestOperatorQueueAndSummary(t *testing.T) {
	truncate(t)
	svc := NewService(testStore)

	a := insertTenant(t, "a")
	b := insertTenant(t, "b")
	epA := insertEndpoint(t, a, "https://a.example/hook", true, false)
	epB := insertEndpoint(t, b, "https://b.example/hook", true, false)

	dueA1 := insertDeliveryAt(t, a, epA, "pending", time.Now().Add(-time.Hour))
	setDeliverySchedule(t, dueA1, time.Now().Add(-10*time.Minute), nil)
	dueA2 := insertDeliveryAt(t, a, epA, "pending", time.Now().Add(-time.Hour))
	setDeliverySchedule(t, dueA2, time.Now().Add(-5*time.Minute), nil)
	dueB := insertDeliveryAt(t, b, epB, "pending", time.Now().Add(-time.Hour))
	setDeliverySchedule(t, dueB, time.Now().Add(-1*time.Minute), nil)
	scheduled := insertDeliveryAt(t, a, epA, "pending", time.Now().Add(-time.Hour))
	setDeliverySchedule(t, scheduled, time.Now().Add(time.Hour), nil)
	inflight := insertDeliveryAt(t, a, epA, "pending", time.Now().Add(-time.Hour))
	lease := time.Now().Add(5 * time.Minute)
	setDeliverySchedule(t, inflight, time.Now().Add(-time.Minute), &lease)
	failed := insertDeliveryAt(t, a, epA, "failed", time.Now().Add(-2*time.Hour))
	setCompleted(t, failed, time.Now().Add(-time.Hour))
	insertAttemptAt(t, a, dueA1, time.Now().Add(-2*time.Minute), 10, "none")
	insertAttemptAt(t, b, dueB, time.Now().Add(-1*time.Minute), 10, "timeout")

	queue, err := svc.Queue(context.Background())
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if queue.PendingDue != 3 || queue.InFlight != 1 || queue.PendingScheduled != 1 {
		t.Fatalf("queue counts = %+v", queue)
	}
	if queue.OldestDueAgeSeconds == nil || *queue.OldestDueAgeSeconds < 500 {
		t.Fatalf("oldest = %v", queue.OldestDueAgeSeconds)
	}
	if queue.FailedLast24h != 1 || queue.AttemptsLast5m != 2 {
		t.Fatalf("failed/attempts = %+v", queue)
	}
	if len(queue.TopTenantsByDue) < 2 || queue.TopTenantsByDue[0].DueCount < queue.TopTenantsByDue[1].DueCount {
		t.Fatalf("top = %+v", queue.TopTenantsByDue)
	}

	summary, err := svc.OperatorSummary(context.Background(), "24h")
	if err != nil {
		t.Fatalf("OperatorSummary: %v", err)
	}
	if summary.TenantCount != 2 {
		t.Fatalf("tenants = %d", summary.TenantCount)
	}
}

func TestOperatorAuthRoutes(t *testing.T) {
	truncate(t)
	handler := NewHandler(NewService(testStore))
	const operatorKey = "operator-secret"
	plaintext, _, hash, err := auth.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	router := chi.NewRouter()
	router.Group(func(r chi.Router) {
		r.Use(auth.Operator(operatorKey))
		r.Mount("/v1/operator/stats", handler.OperatorRoutes())
	})
	router.Group(func(r chi.Router) {
		r.Use(auth.Tenant(&fakeLookup{key: auth.Key{TenantID: uuid.New(), Hash: hash}}, auth.RejectSessions{}))
		r.Mount("/v1/stats", handler.Routes())
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/operator/stats/queue", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no auth status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/operator/stats/queue", nil)
	req.Header.Set("Authorization", "Bearer "+plaintext)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tenant key status = %d body %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/operator/stats/queue", nil)
	req.Header.Set("Authorization", "Bearer "+operatorKey)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("operator status = %d body %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/stats/summary?window=nope", nil)
	req.Header.Set("Authorization", "Bearer "+plaintext)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid window status = %d body %s", rec.Code, rec.Body.String())
	}
}

type fakeLookup struct {
	key auth.Key
}

func (f *fakeLookup) GetByPrefix(context.Context, string) (auth.Key, error) {
	return f.key, nil
}

func insertTenant(t *testing.T, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO tenants (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	return id
}

func insertEndpoint(t *testing.T, tenantID uuid.UUID, rawURL string, active, deleted bool) uuid.UUID {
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

func insertEventAt(t *testing.T, tenantID uuid.UUID, at time.Time) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO events (tenant_id, event_type, payload, webhook_body, created_at)
		VALUES ($1, 'order.created', '{}'::jsonb, '{}', $2)
		RETURNING id
	`, tenantID, at).Scan(&id)
	if err != nil {
		t.Fatalf("insert event: %v", err)
	}
	return id
}

func insertDeliveryAt(t *testing.T, tenantID, endpointID uuid.UUID, status string, at time.Time) uuid.UUID {
	t.Helper()
	eventID := insertEventAt(t, tenantID, at)
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO deliveries (tenant_id, event_id, endpoint_id, status, next_attempt_at, created_at, completed_at)
		VALUES (
		  $1, $2, $3, $4, $5, $5,
		  CASE WHEN $4 = 'pending' THEN NULL::timestamptz ELSE $5::timestamptz END
		)
		RETURNING id
	`, tenantID, eventID, endpointID, status, at).Scan(&id)
	if err != nil {
		t.Fatalf("insert delivery: %v", err)
	}
	return id
}

func insertAttemptAt(t *testing.T, tenantID, deliveryID uuid.UUID, at time.Time, latency int, kind string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO delivery_attempts (
		  delivery_id, tenant_id, attempt_number, status_code, latency_ms,
		  failure_kind, error_text, response_excerpt, created_at
		) VALUES (
		  $1, $2,
		  (SELECT COALESCE(MAX(attempt_number), 0) + 1 FROM delivery_attempts WHERE delivery_id = $1),
		  200, $3, $4, '', '', $5
		)
	`, deliveryID, tenantID, latency, kind, at)
	if err != nil {
		t.Fatalf("insert attempt: %v", err)
	}
}

func setDeliverySchedule(t *testing.T, id uuid.UUID, nextAttemptAt time.Time, leaseUntil *time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		UPDATE deliveries
		SET next_attempt_at = $2, lease_until = $3, updated_at = now()
		WHERE id = $1
	`, id, nextAttemptAt, leaseUntil)
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
}

func setCompleted(t *testing.T, id uuid.UUID, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		UPDATE deliveries SET completed_at = $2, updated_at = $2 WHERE id = $1
	`, id, at)
	if err != nil {
		t.Fatalf("completed: %v", err)
	}
}

func truncate(t *testing.T) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}
