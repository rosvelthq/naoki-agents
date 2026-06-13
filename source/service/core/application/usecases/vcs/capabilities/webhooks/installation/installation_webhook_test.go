package installation_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/installation"
	"naokiagents/service/core/domain/vcs"
)

func newRepo() *testutil.MockVCSInstallationRepository {
	return &testutil.MockVCSInstallationRepository{
		UpsertFn: func(_ context.Context, _ vcs.Installation) (string, error) { return "row-1", nil },
	}
}

func baseCmd(action installation.Action) installation.Command {
	return installation.Command{
		Action:       action,
		Provider:     vcs.ProviderGitHub,
		ExternalID:   "42",
		AccountID:    777,
		AccountLogin: "octo",
		AccountType:  vcs.AccountTypeOrganization,
	}
}

func TestExecute_StatusMappings(t *testing.T) {
	tests := map[installation.Action]vcs.InstallationStatus{
		installation.ActionCreated:                vcs.InstallationStatusActive,
		installation.ActionUnsuspend:              vcs.InstallationStatusActive,
		installation.ActionNewPermissionsAccepted: vcs.InstallationStatusActive,
		installation.ActionSuspend:                vcs.InstallationStatusSuspended,
		installation.ActionDeleted:                vcs.InstallationStatusDeleted,
	}
	for action, want := range tests {
		t.Run(string(action), func(t *testing.T) {
			repo := newRepo()
			var captured vcs.Installation
			repo.UpsertFn = func(_ context.Context, inst vcs.Installation) (string, error) {
				captured = inst
				return "row-1", nil
			}
			uc := installation.NewUseCase(repo)
			if _, err := uc.Execute(context.Background(), baseCmd(action)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if captured.Status != want {
				t.Errorf("status = %q, want %q", captured.Status, want)
			}
			if captured.InstalledByUserID != nil {
				t.Errorf("installed_by_user_id = %v, want nil (preserved by Upsert COALESCE)", captured.InstalledByUserID)
			}
		})
	}
}

func TestExecute_RejectsMissingExternalID(t *testing.T) {
	uc := installation.NewUseCase(newRepo())
	cmd := baseCmd(installation.ActionCreated)
	cmd.ExternalID = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_PropagatesUpsertError(t *testing.T) {
	repo := newRepo()
	repo.UpsertFn = func(_ context.Context, _ vcs.Installation) (string, error) { return "", errors.New("db") }
	uc := installation.NewUseCase(repo)
	if _, err := uc.Execute(context.Background(), baseCmd(installation.ActionCreated)); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_UnknownActionDefaultsToActive(t *testing.T) {
	repo := newRepo()
	var captured vcs.Installation
	repo.UpsertFn = func(_ context.Context, inst vcs.Installation) (string, error) {
		captured = inst
		return "row-1", nil
	}
	uc := installation.NewUseCase(repo)
	cmd := baseCmd("unknown_future_action")
	if _, err := uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captured.Status != vcs.InstallationStatusActive {
		t.Errorf("status = %q, want active (default for unknown actions)", captured.Status)
	}
}
