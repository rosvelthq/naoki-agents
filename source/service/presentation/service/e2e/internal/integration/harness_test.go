//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func requireIntegrationEnv(t *testing.T) {
	t.Helper()
	if os.Getenv("EXTERNALS__SUPABASE__PUBLISHABLE_KEY") == "" {
		t.Skip("EXTERNALS__SUPABASE__PUBLISHABLE_KEY required")
	}
}

func TestHarness_MuxRegistersHealthz(t *testing.T) {
	requireIntegrationEnv(t)
	srv := httptest.NewServer(Mux(t))
	defer srv.Close()

	res, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestHarness_DependenciesWiresAuth(t *testing.T) {
	requireIntegrationEnv(t)
	d := Dependencies(t)
	if d.Infra.AuthProvider == nil {
		t.Fatal("expected auth provider")
	}
	if d.App == nil {
		t.Fatal("expected DI app")
	}
}
