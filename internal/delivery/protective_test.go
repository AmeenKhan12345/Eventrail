package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestStreakIncrementsAndSuccessResets(t *testing.T) {
	truncate(t)
	fixed := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	queue := NewQueueStoreWithConfig(pool, QueueConfig{
		DisableMinFailures: 100,
		DisableAfter:       72 * time.Hour,
		Now:                func() time.Time { return fixed },
	})

	deliveryID := insertDelivery(t, -time.Second, "https://example.com/hook", true, false)
	endpointID := endpointIDFor(t, deliveryID)

	for i := 0; i < 3; i++ {
		claimed, err := queue.Claim(context.Background(), time.Minute)
		if err != nil || claimed == nil {
			t.Fatalf("claim %d: %+v err %v", i, claimed, err)
		}
		err = queue.RecordResult(context.Background(), claimed, Result{
			StatusCode:  http.StatusInternalServerError,
			FailureKind: FailureNon2xx,
			ErrorText:   "status 500",
		}, Outcome{Kind: OutcomeRetry, Delay: time.Second})
		if err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
		setDueNow(t, deliveryID)
	}

	ep := mustEndpointProtective(t, endpointID)
	if ep.consecutive != 3 || ep.failingSince == nil || !ep.active {
		t.Fatalf("after failures: %+v", ep)
	}
	if !ep.failingSince.Equal(fixed) {
		t.Fatalf("failing_since = %v, want %v", ep.failingSince, fixed)
	}

	claimed, err := queue.Claim(context.Background(), time.Minute)
	if err != nil || claimed == nil {
		t.Fatalf("success claim: %+v err %v", claimed, err)
	}
	if err := queue.RecordResult(context.Background(), claimed, Result{FailureKind: FailureNone, StatusCode: 200}, Outcome{Kind: OutcomeSuccess}); err != nil {
		t.Fatalf("success record: %v", err)
	}
	ep = mustEndpointProtective(t, endpointID)
	if ep.consecutive != 0 || ep.failingSince != nil || !ep.active {
		t.Fatalf("after success: %+v", ep)
	}
}

func TestNoDisableWhenOnlyOneThresholdMet(t *testing.T) {
	truncate(t)
	fixed := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	queue := NewQueueStoreWithConfig(pool, QueueConfig{
		DisableMinFailures: 3,
		DisableAfter:       time.Hour,
		Now:                func() time.Time { return fixed },
	})

	t.Run("count met but not age", func(t *testing.T) {
		truncate(t)
		deliveryID := insertDelivery(t, -time.Second, "https://example.com/a", true, false)
		endpointID := endpointIDFor(t, deliveryID)
		for i := 0; i < 3; i++ {
			failOnce(t, queue, deliveryID)
		}
		ep := mustEndpointProtective(t, endpointID)
		if !ep.active || ep.reason != nil || ep.consecutive != 3 {
			t.Fatalf("endpoint = %+v", ep)
		}
	})

	t.Run("age met but not count", func(t *testing.T) {
		truncate(t)
		deliveryID := insertDelivery(t, -time.Second, "https://example.com/b", true, false)
		endpointID := endpointIDFor(t, deliveryID)
		failOnce(t, queue, deliveryID)
		setFailingSince(t, endpointID, fixed.Add(-2*time.Hour))
		failOnce(t, queue, deliveryID)
		ep := mustEndpointProtective(t, endpointID)
		if !ep.active || ep.reason != nil || ep.consecutive != 2 {
			t.Fatalf("endpoint = %+v", ep)
		}
	})
}

func TestDisableWhenBothThresholdsMet(t *testing.T) {
	truncate(t)
	fixed := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	queue := NewQueueStoreWithConfig(pool, QueueConfig{
		DisableMinFailures: 3,
		DisableAfter:       time.Hour,
		Now:                func() time.Time { return fixed },
	})

	deliveryID := insertDelivery(t, -time.Second, "https://example.com/hook", true, false)
	endpointID := endpointIDFor(t, deliveryID)
	failOnce(t, queue, deliveryID)
	setFailingSince(t, endpointID, fixed.Add(-2*time.Hour))
	failOnce(t, queue, deliveryID)
	failOnce(t, queue, deliveryID)

	ep := mustEndpointProtective(t, endpointID)
	if ep.active || ep.reason == nil || *ep.reason != "auto_disabled" || ep.disabledAt == nil || ep.consecutive != 3 {
		t.Fatalf("endpoint = %+v", ep)
	}
}

func TestPendingOfDisabledEndsEndpointUnavailable(t *testing.T) {
	truncate(t)
	box, secret := newBox(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	_, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 1, false, false)
	runWorker(t, newTestWorker(t, box, 1, 0))
	waitFor(t, 5*time.Second, func() bool {
		return mustDelivery(t, ids[0]).status == "failed"
	})
	attempt := mustAttempt(t, ids[0])
	if attempt.kind != string(FailureEndpointUnavailable) {
		t.Fatalf("attempt = %+v", attempt)
	}
}

func TestGoneFailsAndDisablesEndpoint(t *testing.T) {
	truncate(t)
	box, secret := newBox(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
	}))
	defer server.Close()

	tenantID, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 1, true, false)
	endpointID := endpointIDFor(t, ids[0])
	runWorker(t, newTestWorker(t, box, 1, 0))
	waitFor(t, 5*time.Second, func() bool {
		return mustDelivery(t, ids[0]).status == "failed"
	})
	row := mustDelivery(t, ids[0])
	if row.status != "failed" || countAttempts(t, ids[0]) != 1 {
		t.Fatalf("delivery = %+v attempts=%d", row, countAttempts(t, ids[0]))
	}
	ep := mustEndpointProtective(t, endpointID)
	if ep.active || ep.reason == nil || *ep.reason != "endpoint_gone" {
		t.Fatalf("endpoint = %+v tenant=%s", ep, tenantID)
	}
}

func TestRetryAfterScheduling(t *testing.T) {
	truncate(t)
	box, secret := newBox(t)

	t.Run("429 delta seconds", func(t *testing.T) {
		truncate(t)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "7200")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer server.Close()
		_, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 1, true, false)
		worker := newTestWorker(t, box, 1, 0)
		worker.jitter = func() float64 { return 0 }
		runWorker(t, worker)
		waitFor(t, 5*time.Second, func() bool { return countAttempts(t, ids[0]) == 1 })
		row := mustDelivery(t, ids[0])
		if row.status != "pending" {
			t.Fatalf("status = %s", row.status)
		}
		if !row.next.After(time.Now().Add(119 * time.Minute)) {
			t.Fatalf("next_attempt_at = %s, want >= 2h", row.next)
		}
	})

	t.Run("429 http-date", func(t *testing.T) {
		truncate(t)
		fixed := time.Now().UTC().Truncate(time.Second)
		when := fixed.Add(3 * time.Hour).Format(http.TimeFormat)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", when)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer server.Close()
		_, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 1, true, false)
		worker := newTestWorker(t, box, 1, 0)
		worker.jitter = func() float64 { return 0 }
		worker.sender = NewSender(Config{
			Timeout:       time.Second,
			AllowInsecure: true,
			Now:           func() time.Time { return fixed },
		}, PermissivePolicy)
		runWorker(t, worker)
		waitFor(t, 5*time.Second, func() bool { return countAttempts(t, ids[0]) == 1 })
		row := mustDelivery(t, ids[0])
		if !row.next.After(time.Now().Add(170 * time.Minute)) {
			t.Fatalf("next_attempt_at = %s, want ~3h", row.next)
		}
	})

	t.Run("absurd capped at 12h", func(t *testing.T) {
		truncate(t)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "999999")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer server.Close()
		_, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 1, true, false)
		worker := newTestWorker(t, box, 1, 0)
		worker.jitter = func() float64 { return 0 }
		runWorker(t, worker)
		waitFor(t, 5*time.Second, func() bool { return countAttempts(t, ids[0]) == 1 })
		row := mustDelivery(t, ids[0])
		latest := time.Now().Add(12*time.Hour + time.Minute)
		earliest := time.Now().Add(12*time.Hour - time.Minute)
		if row.next.Before(earliest) || row.next.After(latest) {
			t.Fatalf("next_attempt_at = %s, want ~12h", row.next)
		}
	})

	t.Run("500 ignores retry-after", func(t *testing.T) {
		truncate(t)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "7200")
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()
		_, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 1, true, false)
		worker := newTestWorker(t, box, 1, 0)
		worker.jitter = func() float64 { return 0 }
		runWorker(t, worker)
		waitFor(t, 5*time.Second, func() bool { return countAttempts(t, ids[0]) == 1 })
		row := mustDelivery(t, ids[0])
		// First backoff is 30s ±20%, not 2h.
		if row.next.After(time.Now().Add(time.Minute)) {
			t.Fatalf("next_attempt_at = %s, 500 should ignore Retry-After", row.next)
		}
	})
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name string
		raw  string
		want time.Duration
	}{
		{name: "empty", raw: "", want: 0},
		{name: "seconds", raw: "120", want: 120 * time.Second},
		{name: "negative", raw: "-5", want: 0},
		{name: "http-date", raw: now.Add(90 * time.Second).Format(http.TimeFormat), want: 90 * time.Second},
		{name: "past date", raw: now.Add(-time.Minute).Format(http.TimeFormat), want: 0},
		{name: "invalid", raw: "soon", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseRetryAfter(tt.raw, now)
			if got != tt.want {
				t.Fatalf("got %s want %s", got, tt.want)
			}
		})
	}
}

func TestConcurrentWorkersNoDeadlockConsistentCounters(t *testing.T) {
	truncate(t)
	box, secret := newBox(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	fixed := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	queue := NewQueueStoreWithConfig(pool, QueueConfig{
		DisableMinFailures: 1000,
		DisableAfter:       72 * time.Hour,
		Now:                func() time.Time { return fixed },
	})
	testQueue = queue
	t.Cleanup(func() { testQueue = NewQueueStore(pool) })

	_, ids := seedDeliveries(t, box, secret, server.URL, `{"n":1}`, 20, true, false)
	endpointID := endpointIDFor(t, ids[0])

	worker := newTestWorker(t, box, 8, 0)
	worker.queue = queue
	worker.jitter = func() float64 { return 0 }
	runWorker(t, worker)

	waitFor(t, 15*time.Second, func() bool {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM delivery_attempts`).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n >= 20
	})

	ep := mustEndpointProtective(t, endpointID)
	if ep.consecutive != 20 || ep.failingSince == nil {
		t.Fatalf("endpoint counters = %+v", ep)
	}
}

func failOnce(t *testing.T, queue *QueueStore, deliveryID uuid.UUID) {
	t.Helper()
	setDueNow(t, deliveryID)
	claimed, err := queue.Claim(context.Background(), time.Minute)
	if err != nil || claimed == nil {
		t.Fatalf("Claim: %+v err %v", claimed, err)
	}
	err = queue.RecordResult(context.Background(), claimed, Result{
		StatusCode:  500,
		FailureKind: FailureNon2xx,
		ErrorText:   "status 500",
	}, Outcome{Kind: OutcomeRetry, Delay: time.Millisecond})
	if err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
}

type endpointProtective struct {
	active       bool
	consecutive  int
	failingSince *time.Time
	reason       *string
	disabledAt   *time.Time
}

func mustEndpointProtective(t *testing.T, id uuid.UUID) endpointProtective {
	t.Helper()
	var ep endpointProtective
	err := pool.QueryRow(context.Background(), `
		SELECT is_active, consecutive_failures, failing_since, disabled_reason, disabled_at
		FROM endpoints WHERE id = $1
	`, id).Scan(&ep.active, &ep.consecutive, &ep.failingSince, &ep.reason, &ep.disabledAt)
	if err != nil {
		t.Fatalf("endpoint: %v", err)
	}
	return ep
}

func endpointIDFor(t *testing.T, deliveryID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT endpoint_id FROM deliveries WHERE id = $1`, deliveryID).Scan(&id); err != nil {
		t.Fatalf("endpoint id: %v", err)
	}
	return id
}

func setDueNow(t *testing.T, deliveryID uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		UPDATE deliveries
		SET next_attempt_at = now() - interval '1 second',
		    lease_until = NULL,
		    status = 'pending',
		    completed_at = NULL
		WHERE id = $1
	`, deliveryID)
	if err != nil {
		t.Fatalf("set due: %v", err)
	}
}

func setFailingSince(t *testing.T, endpointID uuid.UUID, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		UPDATE endpoints SET failing_since = $2 WHERE id = $1
	`, endpointID, at)
	if err != nil {
		t.Fatalf("set failing_since: %v", err)
	}
}
