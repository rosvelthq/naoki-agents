package projects

import (
	"context"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
)

// ---------------------------------------------------------------------------
// parseRepositoryRef
// ---------------------------------------------------------------------------

func TestParseRepositoryRef(t *testing.T) {
	tests := []struct {
		name       string
		ref        string
		wantLocal  string
		wantRemote string
	}{
		{"ssh url", "git@github.com:org/repo.git", "", "git@github.com:org/repo.git"},
		{"https url", "https://github.com/org/repo.git", "", "https://github.com/org/repo.git"},
		{"absolute local path", "/home/user/projects/myrepo", "/home/user/projects/myrepo", ""},
		{"relative local path", "./relative/path", "./relative/path", ""},
		{"bare name", "myrepo", "myrepo", ""},
		{"empty string", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			local, remote := parseRepositoryRef(tt.ref)
			if local != tt.wantLocal {
				t.Errorf("localPath = %q, want %q", local, tt.wantLocal)
			}
			if remote != tt.wantRemote {
				t.Errorf("remote = %q, want %q", remote, tt.wantRemote)
			}
		})
	}
}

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
