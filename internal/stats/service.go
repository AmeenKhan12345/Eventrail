package stats

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// store is what the service needs. *Store satisfies it.
type store interface {
	Summary(ctx context.Context, tenantID uuid.UUID, since, until time.Time) (Summary, error)
	DeliveryBucketStats(ctx context.Context, tenantID uuid.UUID, since, until time.Time, bucket Bucket) ([]rawBucket, error)
	DeliveryBucketFailureKinds(ctx context.Context, tenantID uuid.UUID, since, until time.Time, bucket Bucket) (map[time.Time]map[string]int64, error)
	EndpointStats(ctx context.Context, tenantID uuid.UUID, since, until time.Time) ([]EndpointStat, error)
	Queue(ctx context.Context) (QueueStats, error)
	OperatorSummary(ctx context.Context, since, until time.Time) (OperatorSummary, error)
}

// Service holds stats query rules.
type Service struct {
	store store
	now   func() time.Time
}

// NewService returns a service that calls the given store.
func NewService(store store) *Service {
	return &Service{store: store, now: time.Now}
}

// Summary returns the tenant summary for the window.
func (s *Service) Summary(ctx context.Context, tenantID uuid.UUID, windowRaw string) (Summary, error) {
	window, since, until, err := s.windowBounds(windowRaw)
	if err != nil {
		return Summary{}, err
	}
	out, err := s.store.Summary(ctx, tenantID, since, until)
	if err != nil {
		return Summary{}, err
	}
	out.Window = window
	return out, nil
}

// DeliverySeries returns the attempt time series with empty buckets filled.
func (s *Service) DeliverySeries(ctx context.Context, tenantID uuid.UUID, windowRaw, bucketRaw string) (DeliverySeries, error) {
	window, since, until, err := s.windowBounds(windowRaw)
	if err != nil {
		return DeliverySeries{}, err
	}
	bucket, err := resolveBucket(window, bucketRaw)
	if err != nil {
		return DeliverySeries{}, err
	}
	stats, err := s.store.DeliveryBucketStats(ctx, tenantID, since, until, bucket)
	if err != nil {
		return DeliverySeries{}, err
	}
	kinds, err := s.store.DeliveryBucketFailureKinds(ctx, tenantID, since, until, bucket)
	if err != nil {
		return DeliverySeries{}, err
	}
	byTime := map[time.Time]rawBucket{}
	for _, b := range stats {
		byTime[b.Bucket.UTC()] = b
	}
	out := DeliverySeries{
		Window:  window,
		Bucket:  bucket,
		Buckets: make([]DeliveryBucket, 0),
	}
	for _, ts := range bucketRange(since, until, bucket) {
		key := ts.UTC()
		b := byTime[key]
		fk := kinds[key]
		if fk == nil {
			fk = map[string]int64{}
		}
		out.Buckets = append(out.Buckets, DeliveryBucket{
			Bucket:       key,
			Attempts:     b.Attempts,
			Successes:    b.Successes,
			P50LatencyMS: b.P50,
			P95LatencyMS: b.P95,
			FailureKinds: fk,
		})
	}
	return out, nil
}

// Endpoints returns per-endpoint stats for the window.
func (s *Service) Endpoints(ctx context.Context, tenantID uuid.UUID, windowRaw string) (EndpointStats, error) {
	window, since, until, err := s.windowBounds(windowRaw)
	if err != nil {
		return EndpointStats{}, err
	}
	rows, err := s.store.EndpointStats(ctx, tenantID, since, until)
	if err != nil {
		return EndpointStats{}, err
	}
	return EndpointStats{Window: window, Endpoints: rows}, nil
}

// Queue returns the operator queue snapshot.
func (s *Service) Queue(ctx context.Context) (QueueStats, error) {
	return s.store.Queue(ctx)
}

// OperatorSummary returns the platform summary for the window.
func (s *Service) OperatorSummary(ctx context.Context, windowRaw string) (OperatorSummary, error) {
	window, since, until, err := s.windowBounds(windowRaw)
	if err != nil {
		return OperatorSummary{}, err
	}
	out, err := s.store.OperatorSummary(ctx, since, until)
	if err != nil {
		return OperatorSummary{}, err
	}
	out.Window = window
	return out, nil
}

func (s *Service) windowBounds(raw string) (Window, time.Time, time.Time, error) {
	if raw == "" {
		raw = string(Window24h)
	}
	var window Window
	var d time.Duration
	switch Window(raw) {
	case Window1h:
		window, d = Window1h, time.Hour
	case Window24h:
		window, d = Window24h, 24*time.Hour
	case Window7d:
		window, d = Window7d, 7*24*time.Hour
	case Window30d:
		window, d = Window30d, 30*24*time.Hour
	default:
		return "", time.Time{}, time.Time{}, InvalidInput("window is invalid")
	}
	until := s.now().UTC()
	since := until.Add(-d)
	return window, since, until, nil
}

func resolveBucket(window Window, raw string) (Bucket, error) {
	if raw == "" {
		switch window {
		case Window1h, Window24h:
			return BucketHour, nil
		default:
			return BucketDay, nil
		}
	}
	switch Bucket(raw) {
	case BucketHour, BucketDay:
		return Bucket(raw), nil
	default:
		return "", InvalidInput("bucket is invalid")
	}
}

func bucketRange(since, until time.Time, bucket Bucket) []time.Time {
	step := time.Hour
	if bucket == BucketDay {
		step = 24 * time.Hour
	}
	start := since.UTC().Truncate(step)
	end := until.UTC().Truncate(step)
	var out []time.Time
	for ts := start; !ts.After(end); ts = ts.Add(step) {
		if !ts.Before(until.UTC()) && !ts.Equal(end) {
			break
		}
		// Include buckets that overlap [since, until).
		bucketEnd := ts.Add(step)
		if bucketEnd.After(since.UTC()) && ts.Before(until.UTC()) {
			out = append(out, ts)
		}
	}
	return out
}
