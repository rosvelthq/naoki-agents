package projects

import (
	"context"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/core/domain/auth"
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
// parseIsstrackerRef
// ---------------------------------------------------------------------------

func TestParseIsstrackerRef(t *testing.T) {
	tests := []struct {
		name          string
		ref           string
		wantAdapter   string
		wantDashboard string
	}{
		{"jira", "jira@PROJ-123", "jira", "PROJ-123"},
		{"github", "github@org/repo", "github", "org/repo"},
		{"linear", "linear@team-abc", "linear", "team-abc"},
		{"no separator", "nodashboard", "nodashboard", ""},
		{"empty adapter", "@empty-adapter", "", "empty-adapter"},
		{"empty dashboard", "empty-dashboard@", "empty-dashboard", ""},
		{"multiple @", "a@b@c", "a", "b@c"},
		{"empty string", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adapter, dashboard := parseIsstrackerRef(tt.ref)
			if adapter != tt.wantAdapter {
				t.Errorf("adapter = %q, want %q", adapter, tt.wantAdapter)
			}
			if dashboard != tt.wantDashboard {
				t.Errorf("dashboardID = %q, want %q", dashboard, tt.wantDashboard)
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
// accountID
// ---------------------------------------------------------------------------

func TestAccountID_Present(t *testing.T) {
	acct := &auth.Account{ID: "a-1", Name: "Alice", Email: "alice@example.com"}
	ctx := authctx.WithAccount(context.Background(), acct)

	req := httptest.NewRequest("GET", "/", nil)
	req = req.WithContext(ctx)

	h := &Handler{}
	got := h.accountID(req)
	if got != "a-1" {
		t.Errorf("accountID = %q, want %q", got, "a-1")
	}
}
