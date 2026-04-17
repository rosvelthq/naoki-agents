package completeuseroauth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/integrations/github/completeuseroauth"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func newUseCase(
	verifyFn func(context.Context, string) (*output.OAuthStatePayload, error),
	exchangeFn func(context.Context, string) (*output.OAuthTokenResult, error),
	upsertFn func(context.Context, vcs.UserIdentity) (string, error),
) *completeuseroauth.UseCase {
	signer := &testutil.MockOAuthStateSigner{VerifyFn: verifyFn}
	client := &testutil.MockVCSUserOAuthClient{ExchangeCodeFn: exchangeFn}
	ids := &testutil.MockVCSUserIdentityRepository{UpsertFn: upsertFn}
	return completeuseroauth.NewUseCase(signer, client, ids)
}

func TestExecute_HappyPath(t *testing.T) {
	uc := newUseCase(
		func(_ context.Context, tok string) (*output.OAuthStatePayload, error) {
			if tok != "state-token" {
				return nil, errors.New("unexpected state")
			}
			return &output.OAuthStatePayload{UserID: "user-1", OrganizationID: "org-1", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute)}, nil
		},
		func(_ context.Context, code string) (*output.OAuthTokenResult, error) {
			if code != "gh-code" {
				return nil, errors.New("unexpected code")
			}
			return &output.OAuthTokenResult{AccessToken: "tok", ProviderUserID: 42, Login: "octocat", Scopes: []string{"read:user"}}, nil
		},
		func(_ context.Context, ident vcs.UserIdentity) (string, error) {
			if ident.AccountID != "user-1" || ident.AccessToken != "tok" {
				t.Errorf("unexpected identity: %+v", ident)
			}
			return "ident-1", nil
		},
	)
	resp, err := uc.Execute(context.Background(), completeuseroauth.Command{
		Code: "gh-code", State: "state-token", AuthenticatedUserID: "user-1",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.IdentityID != "ident-1" || resp.Login != "octocat" || resp.OrganizationID != "org-1" {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestExecute_RejectsUserMismatch(t *testing.T) {
	uc := newUseCase(
		func(context.Context, string) (*output.OAuthStatePayload, error) {
			return &output.OAuthStatePayload{UserID: "someone-else", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute)}, nil
		},
		nil, nil,
	)
	_, err := uc.Execute(context.Background(), completeuseroauth.Command{
		Code: "c", State: "s", AuthenticatedUserID: "user-1",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RejectsInvalidState(t *testing.T) {
	uc := newUseCase(
		func(context.Context, string) (*output.OAuthStatePayload, error) { return nil, errors.New("bad state") },
		nil, nil,
	)
	if _, err := uc.Execute(context.Background(), completeuseroauth.Command{
		Code: "c", State: "bad", AuthenticatedUserID: "user-1",
	}); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RejectsMissingFields(t *testing.T) {
	uc := newUseCase(nil, nil, nil)
	if _, err := uc.Execute(context.Background(), completeuseroauth.Command{State: "s", AuthenticatedUserID: "u"}); err == nil {
		t.Fatal("expected error on missing code")
	}
}
