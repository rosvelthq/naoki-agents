package pullrequestevent_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestevent"
	"naokiagents/service/core/domain/vcs"
)

func baseCmd() pullrequestevent.Command {
	return pullrequestevent.Command{
		Action:         "opened",
		Provider:       vcs.ProviderGitHub,
		InstallationID: "12345",
		RepoFullName:   "octo/nine",
		RepoID:         9,
		PRNumber:       42,
		HeadSHA:        "abc123",
		HeadBranch:     "feature/x",
		BaseBranch:     "main",
		SenderLogin:    "octo",
		DeliveryID:     "delivery-1",
	}
}

func TestExecute_Success(t *testing.T) {
	uc := pullrequestevent.NewUseCase()
	_, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestExecute_RejectsMissingRepo(t *testing.T) {
	uc := pullrequestevent.NewUseCase()
	cmd := baseCmd()
	cmd.RepoFullName = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing repo")
	}
}

func TestExecute_RejectsMissingPRNumber(t *testing.T) {
	uc := pullrequestevent.NewUseCase()
	cmd := baseCmd()
	cmd.PRNumber = 0
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing pr number")
	}
}
