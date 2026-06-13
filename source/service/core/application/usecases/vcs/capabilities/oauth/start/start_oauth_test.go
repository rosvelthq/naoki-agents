package start_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	"naokiagents/service/core/ports/output"
)

func TestExecute_BuildsAuthorizeURLAndPropagatesState(t *testing.T) {
	signer := &testutil.MockOAuthStateSigner{
		SignFn: func(_ context.Context, p output.OAuthStatePayload) (string, error) {
			if p.UserID != "user-1" || p.OrganizationID != "org-1" {
				t.Errorf("payload not propagated: %+v", p)
			}
			return "signed:" + p.UserID, nil
		},
	}
	client := &testutil.MockVCSUserOAuthClient{
		AuthorizeURLFn: func(state string) string {
			return "https://example/authorize?state=" + state
		},
	}
	uc := start.NewUseCase(client, signer)
	resp, err := uc.Execute(context.Background(), start.Command{UserID: "user-1", OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(resp.RedirectURL, "signed:user-1") {
		t.Errorf("redirect missing signed state: %q", resp.RedirectURL)
	}
}

func TestExecute_RejectsMissingFields(t *testing.T) {
	signer := &testutil.MockOAuthStateSigner{
		SignFn: func(context.Context, output.OAuthStatePayload) (string, error) { return "", nil },
	}
	client := &testutil.MockVCSUserOAuthClient{}
	uc := start.NewUseCase(client, signer)
	if _, err := uc.Execute(context.Background(), start.Command{}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := uc.Execute(context.Background(), start.Command{UserID: "u"}); err == nil {
		t.Fatal("expected error for missing org")
	}
}
