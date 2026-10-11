// Package safenet is kept as a compatibility wrapper for platform/safenet.
package safenet

import (
	"context"
	"net/http"
	"time"

	platform "naokiagents/platform/safenet"
)

var ErrBlockedHost = platform.ErrBlockedHost

func CheckRequestURL(ctx context.Context, rawURL string) error {
	return platform.CheckRequestURL(ctx, rawURL)
}
func CheckHost(ctx context.Context, host string) error { return platform.CheckHost(ctx, host) }
func Client(timeout time.Duration) *http.Client        { return platform.Client(timeout) }
