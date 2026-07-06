//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

var (
	rootDeps *dependencies.Dependencies
	depsErr  error
	depsOnce sync.Once
)

// Dependencies returns the shared bootstrapped app (one per test process).
func Dependencies(t *testing.T) *dependencies.Dependencies {
	t.Helper()
	depsOnce.Do(func() {
		cfg, err := config.Load()
		if err != nil {
			depsErr = err
			return
		}
		if cfg.Application.PublishableKey == "" {
			depsErr = fmt.Errorf("EXTERNALS__SUPABASE__PUBLISHABLE_KEY is required for integration tests")
			return
		}
		rootDeps, depsErr = bootstrap.Bootstrap(cfg, context.Background())
	})
	if depsErr != nil {
		t.Fatalf("bootstrap: %v", depsErr)
	}
	return rootDeps
}

// Mux builds the same HTTP mux as production (bootstrap.ConfigureHTTPMux).
func Mux(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, Dependencies(t))
	return mux
}
