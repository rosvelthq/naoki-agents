package projects

import (
	"context"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
)

func TestOrganizationID_Present(t *testing.T) {
	ctx := authctx.WithOrganizationID(context.Background(), "org-1")

	req := httptest.NewRequest("GET", "/", nil)
	req = req.WithContext(ctx)

	h := &Handler{}
	got := h.organizationID(req)
	if got != "org-1" {
		t.Errorf("organizationID = %q, want %q", got, "org-1")
	}
}
