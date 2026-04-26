package completeinstall_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/integrations/github/completeinstall"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func validSigner(userID string) *testutil.MockInstallStateSigner {
	return &testutil.MockInstallStateSigner{
		VerifyFn: func(_ context.Context, _ string) (*output.InstallStatePayload, error) {
			return &output.InstallStatePayload{
				UserID:    userID,
				Nonce:     "n",
				ExpiresAt: time.Now().Add(time.Minute),
			}, nil
		},
	}
}

func validAppClient() *testutil.MockVCSAppClient {
	return &testutil.MockVCSAppClient{
		GetInstallationFn: func(_ context.Context, externalID string) (*vcs.Installation, error) {
			return &vcs.Installation{
				Provider:        vcs.ProviderGitHub,
				InstallationRID: externalID,
				AccountRID:      777,
				AccountLogin:    "octo-org",
				AccountType:     vcs.AccountTypeOrganization,
				Status:          vcs.InstallationStatusActive,
			}, nil
		},
	}
}

func validRepo() *testutil.MockVCSInstallationRepository {
	return &testutil.MockVCSInstallationRepository{
		UpsertFn: func(_ context.Context, _ vcs.Installation) (string, error) { return "row-1", nil },
	}
}

func TestExecute_HappyPath(t *testing.T) {
	uc := completeinstall.NewUseCase(validSigner("user-1"), validAppClient(), validRepo())
	resp, err := uc.Execute(context.Background(), completeinstall.Command{
		State: "tok", ExternalID: "12345", AuthenticatedUserID: "user-1",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.InstallationID != "row-1" || resp.AccountLogin != "octo-org" {
		t.Errorf("response = %+v", resp)
	}
}

func TestExecute_PersistsInstalledByUserID(t *testing.T) {
	var captured vcs.Installation
	repo := &testutil.MockVCSInstallationRepository{
		UpsertFn: func(_ context.Context, inst vcs.Installation) (string, error) {
			captured = inst
			return "row-1", nil
		},
	}
	uc := completeinstall.NewUseCase(validSigner("user-1"), validAppClient(), repo)
	if _, err := uc.Execute(context.Background(), completeinstall.Command{
		State: "tok", ExternalID: "1", AuthenticatedUserID: "user-1",
	}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captured.InstalledByUserID == nil || *captured.InstalledByUserID != "user-1" {
		t.Errorf("installed_by_user_id not persisted: %+v", captured.InstalledByUserID)
	}
}

func TestExecute_RejectsUserMismatch(t *testing.T) {
	uc := completeinstall.NewUseCase(validSigner("user-1"), validAppClient(), validRepo())
	_, err := uc.Execute(context.Background(), completeinstall.Command{
		State: "tok", ExternalID: "1", AuthenticatedUserID: "user-2",
	})
	if err == nil {
		t.Fatal("expected mismatch error")
	}
}

func TestExecute_RejectsBadState(t *testing.T) {
	signer := &testutil.MockInstallStateSigner{
		VerifyFn: func(_ context.Context, _ string) (*output.InstallStatePayload, error) {
			return nil, errors.New("invalid")
		},
	}
	uc := completeinstall.NewUseCase(signer, validAppClient(), validRepo())
	_, err := uc.Execute(context.Background(), completeinstall.Command{
		State: "bad", ExternalID: "1", AuthenticatedUserID: "user-1",
	})
	if err == nil {
		t.Fatal("expected verify error")
	}
}

func TestExecute_RejectsMissingFields(t *testing.T) {
	uc := completeinstall.NewUseCase(validSigner("u"), validAppClient(), validRepo())
	for _, cmd := range []completeinstall.Command{
		{ExternalID: "1", AuthenticatedUserID: "u"},
		{State: "s", AuthenticatedUserID: "u"},
		{State: "s", ExternalID: "1"},
	} {
		if _, err := uc.Execute(context.Background(), cmd); err == nil {
			t.Errorf("expected error for cmd %+v", cmd)
		}
	}
}

func TestExecute_PropagatesAppClientError(t *testing.T) {
	app := &testutil.MockVCSAppClient{
		GetInstallationFn: func(_ context.Context, _ string) (*vcs.Installation, error) {
			return nil, errors.New("github 500")
		},
	}
	uc := completeinstall.NewUseCase(validSigner("u"), app, validRepo())
	_, err := uc.Execute(context.Background(), completeinstall.Command{
		State: "s", ExternalID: "1", AuthenticatedUserID: "u",
	})
	if err == nil {
		t.Fatal("expected app client error to propagate")
	}
}
