//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func TestIntegration_Bootstrap_RealEnv(t *testing.T) {
	if os.Getenv("EXTERNALS__SUPABASE__PUBLISHABLE_KEY") == "" {
		t.Skip("EXTERNALS__SUPABASE__PUBLISHABLE_KEY required")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}

	deps, err := bootstrap.Bootstrap(cfg, context.Background())
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	defer deps.Close()

	if deps.Infra.AuthProvider == nil {
		t.Fatal("expected auth provider")
	}
	if deps.Infra.PermissionEnforcer == nil {
		t.Fatal("expected permission enforcer")
	}
	if deps.UseCases.Signup == nil {
		t.Fatal("expected register use case")
	}
	if deps.Infra.WorkerPool == nil {
		t.Fatal("expected worker pool")
	}
}

func TestIntegration_Bootstrap_RejectsSlugWithoutInstallSecret(t *testing.T) {
	if os.Getenv("EXTERNALS__SUPABASE__PUBLISHABLE_KEY") == "" {
		t.Skip("EXTERNALS__SUPABASE__PUBLISHABLE_KEY required")
	}
	if os.Getenv("EXTERNALS__GITHUB__APP__ID") == "" {
		t.Skip("GitHub App env required to exercise install wiring")
	}
	if os.Getenv("EXTERNALS__GITHUB__PRIVATE_KEY") == "" && os.Getenv("EXTERNALS__GITHUB__PRIVATE_KEY_PATH") == "" {
		t.Skip("GitHub App private key env required to exercise install wiring")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	cfg.GitHub.App.Slug = "integration-test-slug"
	cfg.GitHub.App.InstallStateSecret = ""

	_, err = bootstrap.Bootstrap(cfg, context.Background())
	if err == nil {
		t.Fatal("expected bootstrap to fail")
	}
	if !strings.Contains(err.Error(), "GITHUB_INSTALL_STATE_SECRET") {
		t.Fatalf("error = %v", err)
	}
}

func TestIntegration_ConfigureHTTPMux_HealthViaHarnessDeps(t *testing.T) {
	if os.Getenv("EXTERNALS__SUPABASE__PUBLISHABLE_KEY") == "" {
		t.Skip("EXTERNALS__SUPABASE__PUBLISHABLE_KEY required")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	deps, err := bootstrap.Bootstrap(cfg, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer deps.Close()

	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	_, pattern := mux.Handler(req)
	if pattern == "" {
		t.Fatal("healthz not registered")
	}
}
