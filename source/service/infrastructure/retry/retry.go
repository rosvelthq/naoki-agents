// Package retry is the legacy import path for naokiagents/platform/retry.
package retry

import (
	"context"
	"net/http"
	"time"

	platformretry "naokiagents/platform/retry"
)

type ErrorClass = platformretry.ErrorClass

const (
	ClassTransient      = platformretry.ClassTransient
	ClassRateLimit      = platformretry.ClassRateLimit
	ClassServerError    = platformretry.ClassServerError
	ClassTimeout        = platformretry.ClassTimeout
	ClassBadRequest     = platformretry.ClassBadRequest
	ClassUnauthorized   = platformretry.ClassUnauthorized
	ClassNotFound       = platformretry.ClassNotFound
	ClassContextTooLong = platformretry.ClassContextTooLong
	ClassPermanent      = platformretry.ClassPermanent
)

type Config = platformretry.Config
type Error = platformretry.Error
type Classifier = platformretry.Classifier

func DefaultConfig() Config { return platformretry.DefaultConfig() }

func WithRetry[T any](ctx context.Context, cfg Config, classify Classifier, fn func(context.Context) (T, error)) (T, error) {
	return platformretry.WithRetry(ctx, cfg, classify, fn)
}

func ClassifyHTTPStatus(status int) ErrorClass { return platformretry.ClassifyHTTPStatus(status) }

func ClassifyConnError(err error) ErrorClass { return platformretry.ClassifyConnError(err) }

func ParseRetryAfter(header string) time.Duration { return platformretry.ParseRetryAfter(header) }

func IsPromptTooLong(msg string) bool { return platformretry.IsPromptTooLong(msg) }

func NewHTTPClient(responseHeaderTimeout time.Duration) *http.Client {
	return platformretry.NewHTTPClient(responseHeaderTimeout)
}
