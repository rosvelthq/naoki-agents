package projects

import (
	"context"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
)

// ---------------------------------------------------------------------------
// parseDirectiveRef
// ---------------------------------------------------------------------------

func TestParseDirectiveRef(t *testing.T) {
	tests := []struct {
		name     string
		ref      string
		wantKind string
		wantName string
	}{
		{"command", "COMMAND:build", "COMMAND", "build"},
		{"rule", "RULE:no-force-push", "RULE", "no-force-push"},
		{"guide", "GUIDE:onboarding", "GUIDE", "onboarding"},
		{"convention", "CONVENTION:naming", "CONVENTION", "naming"},
		{"workflow", "WORKFLOW:deploy", "WORKFLOW", "deploy"},
		{"no separator", "invalidformat", "invalidformat", ""},
		{"empty kind", ":no-kind", "", "no-kind"},
		{"empty name", "COMMAND:", "COMMAND", ""},
		{"multiple colons", "RULE:name:with:colons", "RULE", "name:with:colons"},
		{"empty string", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, name := parseDirectiveRef(tt.ref)
			if kind != tt.wantKind {
				t.Errorf("kind = %q, want %q", kind, tt.wantKind)
			}
			if name != tt.wantName {
				t.Errorf("name = %q, want %q", name, tt.wantName)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// organizationID
// ---------------------------------------------------------------------------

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
