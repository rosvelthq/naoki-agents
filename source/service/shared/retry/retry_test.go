package retry

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestWithRetry_SuccessOnFirstAttempt(t *testing.T) {
	var calls int
	result, err := WithRetry(context.Background(), testCfg(), alwaysRetryable, func(_ context.Context) (string, error) {
		calls++
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if result != "ok" {
		t.Errorf("got %q", result)
	}
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
}

func TestWithRetry_SuccessAfterTransientFailures(t *testing.T) {
	var calls int
	result, err := WithRetry(context.Background(), testCfg(), alwaysRetryable, func(_ context.Context) (string, error) {
		calls++
		if calls <= 2 {
			return "", fmt.Errorf("transient %d", calls)
		}
		return "recovered", nil
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if result != "recovered" {
		t.Errorf("got %q", result)
	}
	if calls != 3 {
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestWithRetry_ExhaustsRetries(t *testing.T) {
	cfg := testCfg()
	cfg.MaxRetries = 2

	var calls int
	_, err := WithRetry(context.Background(), cfg, alwaysRetryable, func(_ context.Context) (string, error) {
		calls++
		return "", fmt.Errorf("fail %d", calls)
	})
	if err == nil {
		t.Fatal("expected error")
	}
	// 1 initial + 2 retries = 3
	if calls != 3 {
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestWithRetry_NonRetryableStopsImmediately(t *testing.T) {
	classify := func(_ error) ErrorClass { return ClassBadRequest }
	var calls int
	_, err := WithRetry(context.Background(), testCfg(), classify, func(_ context.Context) (string, error) {
		calls++
		return "", fmt.Errorf("bad request")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
}

func TestWithRetry_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var calls int
	_, err := WithRetry(ctx, testCfg(), alwaysRetryable, func(_ context.Context) (string, error) {
		calls++
		return "", fmt.Errorf("fail")
	})
	// First call happens, then context cancel prevents retry.
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestWithRetry_RetryAfterHonoured(t *testing.T) {
	cfg := testCfg()
	cfg.MaxRetries = 1
	cfg.BaseDelay = 10 * time.Second // large base to ensure retry-after wins

	classify := func(_ error) ErrorClass { return ClassRateLimit }
	var calls int
	start := time.Now()

	_, err := WithRetry(context.Background(), cfg, classify, func(_ context.Context) (string, error) {
		calls++
		if calls == 1 {
			return "", &Error{
				Class:      ClassRateLimit,
				StatusCode: 429,
				Message:    "rate limited",
				RetryAfter: 10 * time.Millisecond,
			}
		}
		return "ok", nil
	})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	// Should have used RetryAfter (10ms) not BaseDelay (10s).
	if elapsed > 2*time.Second {
		t.Errorf("took %v, expected ~10ms delay (RetryAfter), not BaseDelay", elapsed)
	}
}

func TestWithRetry_ExponentialBackoffTiming(t *testing.T) {
	cfg := Config{
		MaxRetries: 3,
		BaseDelay:  10 * time.Millisecond,
		MaxDelay:   1 * time.Second,
	}
	var calls int
	start := time.Now()

	WithRetry(context.Background(), cfg, alwaysRetryable, func(_ context.Context) (string, error) {
		calls++
		return "", fmt.Errorf("fail")
	})
	elapsed := time.Since(start)

	// Delays: 10ms + jitter, 20ms + jitter, 40ms + jitter
	// Total minimum ~70ms, plus jitter up to ~30ms each = ~160ms max
	// Be generous with tolerance.
	if elapsed < 50*time.Millisecond {
		t.Errorf("backoff too fast: %v", elapsed)
	}
	if elapsed > 2*time.Second {
		t.Errorf("backoff too slow: %v", elapsed)
	}
}

func TestErrorClass_Retryable(t *testing.T) {
	retryable := []ErrorClass{ClassTransient, ClassRateLimit, ClassServerError, ClassTimeout}
	for _, c := range retryable {
		if !c.Retryable() {
			t.Errorf("%d should be retryable", c)
		}
	}
	nonRetryable := []ErrorClass{ClassBadRequest, ClassUnauthorized, ClassNotFound, ClassContextTooLong, ClassPermanent}
	for _, c := range nonRetryable {
		if c.Retryable() {
			t.Errorf("%d should NOT be retryable", c)
		}
	}
}

func TestError_ErrorMessage(t *testing.T) {
	e := &Error{Class: ClassRateLimit, StatusCode: 429, Message: "rate limited"}
	if e.Error() != "rate limited" {
		t.Errorf("got %q", e.Error())
	}
	e2 := &Error{Class: ClassTransient, Err: fmt.Errorf("conn reset")}
	if e2.Error() != "conn reset" {
		t.Errorf("got %q", e2.Error())
	}
}

// --- helpers ---

func testCfg() Config {
	return Config{
		MaxRetries: 5,
		BaseDelay:  1 * time.Millisecond,
		MaxDelay:   50 * time.Millisecond,
	}
}

func alwaysRetryable(_ error) ErrorClass { return ClassTransient }
