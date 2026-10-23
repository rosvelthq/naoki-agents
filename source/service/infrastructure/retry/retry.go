// Package retry handles transient LLM API failures. By default it makes
// up to 10 retries with exponential backoff, a 500 ms base delay and a
// 32 s cap before adding jitter. Retry-After overrides the delay.
package retry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"
)

// ErrorClass categorises LLM API errors for retry decisions.
type ErrorClass int

const (
	ClassTransient      ErrorClass = iota // network blip, connection reset
	ClassRateLimit                        // 429
	ClassServerError                      // 500-599
	ClassTimeout                          // 408, context deadline
	ClassBadRequest                       // 400 — do not retry
	ClassUnauthorized                     // 401 / 403 — do not retry
	ClassNotFound                         // 404 — do not retry
	ClassContextTooLong                   // prompt is too long — surface for truncation
	ClassPermanent                        // everything else — do not retry
)

// String names the class for logs.
func (c ErrorClass) String() string {
	switch c {
	case ClassTransient:
		return "transient"
	case ClassRateLimit:
		return "rate_limit"
	case ClassServerError:
		return "server_error"
	case ClassTimeout:
		return "timeout"
	case ClassBadRequest:
		return "bad_request"
	case ClassUnauthorized:
		return "unauthorized"
	case ClassNotFound:
		return "not_found"
	case ClassContextTooLong:
		return "context_too_long"
	default:
		return "permanent"
	}
}

// Retryable reports whether the error class is safe to retry.
func (c ErrorClass) Retryable() bool {
	switch c {
	case ClassTransient, ClassRateLimit, ClassServerError, ClassTimeout:
		return true
	default:
		return false
	}
}

// Config controls retry behaviour.
type Config struct {
	MaxRetries int           // default 10
	BaseDelay  time.Duration // default 500ms
	MaxDelay   time.Duration // default 32s
}

// DefaultConfig returns the default retry settings.
func DefaultConfig() Config {
	return Config{
		MaxRetries: 10,
		BaseDelay:  500 * time.Millisecond,
		MaxDelay:   32 * time.Second,
	}
}

// Error wraps an API error with classification metadata.
type Error struct {
	Class      ErrorClass
	StatusCode int
	Message    string
	RetryAfter time.Duration // from Retry-After header; 0 if absent
	Err        error         // original error
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("LLM API error (class %d, status %d)", e.Class, e.StatusCode)
}

func (e *Error) Unwrap() error { return e.Err }

// Classifier maps a raw error to an ErrorClass.
type Classifier func(error) ErrorClass

// WithRetry calls fn up to cfg.MaxRetries+1 times with exponential backoff.
// On error, classify determines the error class. Non-retryable errors are
// returned immediately. If the error is a *Error carrying a RetryAfter
// duration, that value overrides the computed delay.
func WithRetry[T any](ctx context.Context, cfg Config, classify Classifier, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	var lastErr error

	for attempt := 0; attempt <= cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			delay := computeDelay(cfg, attempt, lastErr)
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return zero, ctx.Err()
			}
		}

		start := time.Now()
		result, err := fn(ctx)
		if err == nil {
			return result, nil
		}

		class := classify(err)
		if !class.Retryable() {
			return zero, err
		}
		lastErr = err
		// Retries are otherwise invisible: a slow provider and a provider that
		// keeps timing out look the same from the outside.
		if attempt < cfg.MaxRetries {
			slog.Warn("llm call retrying", "attempt", attempt+1, "max_attempts", cfg.MaxRetries+1,
				"class", class.String(), "attempt_ms", time.Since(start).Milliseconds(), "err", err.Error())
		}
	}

	return zero, fmt.Errorf("request failed after %d attempts: %w", cfg.MaxRetries+1, lastErr)
}

func computeDelay(cfg Config, attempt int, lastErr error) time.Duration {
	// Honour Retry-After if present.
	var re *Error
	if errors.As(lastErr, &re) && re.RetryAfter > 0 {
		return re.RetryAfter
	}

	// Exponential: base * 2^(attempt-1), capped at max.
	delay := cfg.BaseDelay * time.Duration(1<<uint(attempt-1))
	if delay > cfg.MaxDelay {
		delay = cfg.MaxDelay
	}

	// Add jitter: [0, BaseDelay).
	jitter := time.Duration(rand.Int64N(int64(cfg.BaseDelay)))
	return delay + jitter
}
