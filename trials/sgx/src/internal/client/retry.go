package client

import (
	"context"
	"math/rand"
	"strconv"
	"time"
)

// backoffWithJitter returns the wait duration for attempt n (0-indexed).
// Spec: base-2 exponential (1s, 2s, 4s) plus 0-500ms jitter, with
// Retry-After (in seconds) overriding the base.
func backoffWithJitter(attempt int, retryAfter time.Duration) time.Duration {
	base := time.Second << attempt // 1s, 2s, 4s, 8s
	if retryAfter > 0 {
		base = retryAfter
	}
	jitter := time.Duration(rand.Int63n(int64(500 * time.Millisecond)))
	return base + jitter
}

// parseRetryAfter reads the Retry-After header value as a seconds count.
// Returns 0 on parse failure (caller falls back to exponential base).
func parseRetryAfter(raw string) time.Duration {
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

// sleep blocks for d unless ctx is cancelled first.
func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
