package pullrequestreviewevent_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewevent"
	"naokiagents/service/core/domain/vcs"
)

func baseCmd() pullrequestreviewevent.Command {
	return pullrequestreviewevent.Command{
		Action:         "submitted",
		Provider:       vcs.ProviderGitHub,
		InstallationID: "12345",
		RepoFullName:   "octo/nine",
		PRNumber:       42,
		ReviewState:    "approved",
		ReviewBody:     "lgtm",
		ReviewerLogin:  "reviewer",
		SubmittedAt:    time.Unix(0, 0).UTC(),
		DeliveryID:     "delivery-1",
	}
}

func TestExecute_Success(t *testing.T) {
	uc := pullrequestreviewevent.NewUseCase()
	_, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestExecute_RejectsMissingRepo(t *testing.T) {
	uc := pullrequestreviewevent.NewUseCase()
	cmd := baseCmd()
	cmd.RepoFullName = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing repo")
	}
}

func TestExecute_RejectsMissingPRNumber(t *testing.T) {
	uc := pullrequestreviewevent.NewUseCase()
	cmd := baseCmd()
	cmd.PRNumber = 0
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing pr number")
	}
}
