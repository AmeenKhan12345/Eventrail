package stats

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrInvalidInput marks a refused query parameter.
var ErrInvalidInput = errors.New("invalid input")

// ValidationError carries a client-facing message.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrInvalidInput
}

// InvalidInput builds a ValidationError.
func InvalidInput(message string) error {
	return &ValidationError{Message: message}
}

// Window is a allowed stats lookback.
type Window string

const (
	Window1h  Window = "1h"
	Window24h Window = "24h"
	Window7d  Window = "7d"
	Window30d Window = "30d"
)

// Bucket is a time-series grain.
type Bucket string

const (
	BucketHour Bucket = "hour"
	BucketDay  Bucket = "day"
)

// Summary is GET /v1/stats/summary.
type Summary struct {
	Window              Window           `json:"window"`
	EventsReceived      int64            `json:"events_received"`
	DeliveriesByStatus  map[string]int64 `json:"deliveries_by_status"`
	DeliverySuccessRate *float64         `json:"delivery_success_rate"`
	EndpointsActive     int64            `json:"endpoints_active"`
	EndpointsDisabled   int64            `json:"endpoints_disabled"`
	PendingBacklog      int64            `json:"pending_backlog"`
}

// DeliveryBucket is one point in GET /v1/stats/deliveries.
type DeliveryBucket struct {
	Bucket       time.Time        `json:"bucket"`
	Attempts     int64            `json:"attempts"`
	Successes    int64            `json:"successes"`
	P50LatencyMS float64          `json:"p50_latency_ms"`
	P95LatencyMS float64          `json:"p95_latency_ms"`
	FailureKinds map[string]int64 `json:"failure_kinds"`
}

// DeliverySeries is GET /v1/stats/deliveries.
type DeliverySeries struct {
	Window  Window           `json:"window"`
	Bucket  Bucket           `json:"bucket"`
	Buckets []DeliveryBucket `json:"buckets"`
}

// EndpointStat is one row in GET /v1/stats/endpoints.
type EndpointStat struct {
	EndpointID          uuid.UUID  `json:"endpoint_id"`
	URL                 string     `json:"url"`
	IsActive            bool       `json:"is_active"`
	DisabledReason      *string    `json:"disabled_reason"`
	FailingSince        *time.Time `json:"failing_since"`
	ConsecutiveFailures int64      `json:"consecutive_failures"`
	Attempts            int64      `json:"attempts"`
	Successes           int64      `json:"successes"`
	SuccessRate         *float64   `json:"success_rate"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
	P95LatencyMS        float64    `json:"p95_latency_ms"`
}

// EndpointStats is GET /v1/stats/endpoints.
type EndpointStats struct {
	Window    Window         `json:"window"`
	Endpoints []EndpointStat `json:"endpoints"`
}

// TenantBacklog is one entry in the operator queue top list.
type TenantBacklog struct {
	TenantID uuid.UUID `json:"tenant_id"`
	DueCount int64     `json:"due_count"`
}

// QueueStats is GET /v1/operator/stats/queue.
type QueueStats struct {
	PendingDue          int64           `json:"pending_due"`
	InFlight            int64           `json:"in_flight"`
	PendingScheduled    int64           `json:"pending_scheduled"`
	OldestDueAgeSeconds *float64        `json:"oldest_due_age_seconds"`
	FailedLast24h       int64           `json:"failed_last_24h"`
	AttemptsLast5m      int64           `json:"attempts_last_5m"`
	TopTenantsByDue     []TenantBacklog `json:"top_tenants_by_due"`
}

// OperatorSummary is GET /v1/operator/stats/summary.
type OperatorSummary struct {
	Window              Window           `json:"window"`
	TenantCount         int64            `json:"tenant_count"`
	EventsReceived      int64            `json:"events_received"`
	DeliveriesByStatus  map[string]int64 `json:"deliveries_by_status"`
	DeliverySuccessRate *float64         `json:"delivery_success_rate"`
}
