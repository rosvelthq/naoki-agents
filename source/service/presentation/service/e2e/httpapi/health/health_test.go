//go:build integration

package health

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/presentation/service/e2e/internal/integration"
)

func TestHTTPAPI_Healthz(t *testing.T) {
	srv := httptest.NewServer(integration.Mux(t))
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
