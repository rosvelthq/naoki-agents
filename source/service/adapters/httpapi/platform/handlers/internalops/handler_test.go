package internalops_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/internalops"
)

func TestReloadDisabledWithoutBootSecret(t *testing.T) {
	h := internalops.NewHandler(internalops.ReloadFunc(func(context.Context) error { return nil }), "")
	response := httptest.NewRecorder()
	h.ReloadAppvars(response, httptest.NewRequest(http.MethodPost, "/internal/appvars/reload", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status=%d", response.Code)
	}
}
