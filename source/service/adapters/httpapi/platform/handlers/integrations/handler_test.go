package integrations_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/adapters/httpapi/platform/handlers/integrations"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/core/application/usecases/testutil"
	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	domainauth "naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

var testAccount = &domainauth.Account{ID: "user-1"}

func withAuth(req *http.Request) *http.Request {
	return req.WithContext(authctx.WithAccount(req.Context(), testAccount))
}

func newHandler(successRedirect string) *integrations.Handler {
	signer := &testutil.MockInstallStateSigner{
		SignFn: func(_ context.Context, p output.InstallStatePayload) (string, error) {
			return "signed:" + p.UserID, nil
		},
		VerifyFn: func(_ context.Context, tok string) (*output.InstallStatePayload, error) {
			return &output.InstallStatePayload{
				UserID: strings.TrimPrefix(tok, "signed:"),
				Nonce:  "n", ExpiresAt: time.Now().Add(time.Minute),
			}, nil
		},
	}
	app := &testutil.MockVCSAppClient{
		GetInstallationFn: func(_ context.Context, externalID string) (*vcs.Installation, error) {
			return &vcs.Installation{
				Provider: vcs.ProviderGitHub, InstallationRID: externalID,
				AccountRID: 1, AccountLogin: "octo", AccountType: vcs.AccountTypeOrganization,
				Status: vcs.InstallationStatusActive,
			}, nil
		},
	}
	repo := &testutil.MockVCSInstallationRepository{
		UpsertFn: func(_ context.Context, _ vcs.Installation) (string, error) { return "row-1", nil },
	}
	startUC := startinstall.NewUseCase(startinstall.Config{AppSlug: "naoki-test"}, signer)
	completeUC := completeinstall.NewUseCase(signer, app, repo)
	return integrations.NewHandler(startUC, completeUC, successRedirect)
}

func TestStartGitHubInstall_Success(t *testing.T) {
	h := newHandler("")
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/integrations/github/install/start", nil))
	rec := httptest.NewRecorder()
	h.StartGitHubInstall(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		RedirectURL string `json:"redirect_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(resp.RedirectURL, "/apps/naoki-test/installations/new") {
		t.Errorf("unexpected redirect url: %s", resp.RedirectURL)
	}
	if !strings.Contains(resp.RedirectURL, "state=signed%3Auser-1") {
		t.Errorf("state missing from URL: %s", resp.RedirectURL)
	}
}

func TestStartGitHubInstall_Unauthenticated(t *testing.T) {
	h := newHandler("")
	req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/install/start", nil)
	rec := httptest.NewRecorder()
	h.StartGitHubInstall(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestCompleteGitHubInstall_RedirectsOnSuccess(t *testing.T) {
	h := newHandler("http://localhost:5173/integrations/github/installed")
	req := withAuth(httptest.NewRequest(http.MethodGet,
		"/v1/integrations/github/install/callback?state=signed:user-1&installation_id=42", nil))
	rec := httptest.NewRecorder()
	h.CompleteGitHubInstall(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "status=ok") || !strings.Contains(loc, "account=octo") {
		t.Errorf("location missing status/account: %s", loc)
	}
}

func TestCompleteGitHubInstall_RedirectsOnError(t *testing.T) {
	h := newHandler("http://localhost:5173/integrations/github/installed")
	req := withAuth(httptest.NewRequest(http.MethodGet,
		"/v1/integrations/github/install/callback?state=signed:other-user&installation_id=42", nil))
	rec := httptest.NewRecorder()
	h.CompleteGitHubInstall(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "status=error") {
		t.Errorf("expected status=error in redirect, got %q", loc)
	}
}

func TestCompleteGitHubInstall_NoRedirect_FallbackJSON(t *testing.T) {
	h := newHandler("")
	req := withAuth(httptest.NewRequest(http.MethodGet,
		"/v1/integrations/github/install/callback?state=signed:user-1&installation_id=42", nil))
	rec := httptest.NewRecorder()
	h.CompleteGitHubInstall(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["status"] != "ok" {
		t.Errorf("status = %q", resp["status"])
	}
}
