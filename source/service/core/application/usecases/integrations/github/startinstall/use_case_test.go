package startinstall_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/integrations/github/startinstall"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/ports/output"
)

func newSigner() *testutil.MockInstallStateSigner {
	return &testutil.MockInstallStateSigner{
		SignFn: func(_ context.Context, p output.InstallStatePayload) (string, error) {
			return "signed:" + p.UserID + ":" + p.Nonce, nil
		},
	}
}

func TestExecute_BuildsRedirectURL(t *testing.T) {
	uc := startinstall.NewUseCase(startinstall.Config{AppSlug: "naoki-test"}, newSigner())
	resp, err := uc.Execute(context.Background(), startinstall.Command{UserID: "user-1"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	u, err := url.Parse(resp.RedirectURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if u.Host != "github.com" {
		t.Errorf("host = %q, want github.com", u.Host)
	}
	if u.Path != "/apps/naoki-test/installations/new" {
		t.Errorf("path = %q", u.Path)
	}
	state := u.Query().Get("state")
	if !strings.HasPrefix(state, "signed:user-1:") {
		t.Errorf("state = %q, want prefix 'signed:user-1:'", state)
	}
}

func TestExecute_RejectsMissingUser(t *testing.T) {
	uc := startinstall.NewUseCase(startinstall.Config{AppSlug: "naoki-test"}, newSigner())
	if _, err := uc.Execute(context.Background(), startinstall.Command{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RejectsMissingSlug(t *testing.T) {
	uc := startinstall.NewUseCase(startinstall.Config{}, newSigner())
	if _, err := uc.Execute(context.Background(), startinstall.Command{UserID: "u"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_PassesThroughSignerError(t *testing.T) {
	signer := newSigner()
	signer.SignFn = func(_ context.Context, _ output.InstallStatePayload) (string, error) {
		return "", context.DeadlineExceeded
	}
	uc := startinstall.NewUseCase(startinstall.Config{AppSlug: "x"}, signer)
	if _, err := uc.Execute(context.Background(), startinstall.Command{UserID: "u"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_ExpiryWindow(t *testing.T) {
	var captured output.InstallStatePayload
	signer := &testutil.MockInstallStateSigner{
		SignFn: func(_ context.Context, p output.InstallStatePayload) (string, error) {
			captured = p
			return "ok", nil
		},
	}
	uc := startinstall.NewUseCase(startinstall.Config{AppSlug: "x"}, signer)
	before := time.Now()
	_, err := uc.Execute(context.Background(), startinstall.Command{UserID: "u", InitiatingOrganizationID: "o"})
	after := time.Now()
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captured.InitiatingOrganizationID != "o" {
		t.Errorf("orgID not propagated")
	}
	if captured.ExpiresAt.Before(before.Add(time.Minute)) || captured.ExpiresAt.After(after.Add(20*time.Minute)) {
		t.Errorf("expiry %v outside expected window", captured.ExpiresAt)
	}
}
