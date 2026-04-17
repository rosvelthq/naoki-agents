package pushevent_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/integrations/github/webhooks/pushevent"
	"naokiagents/service/core/domain/vcs"
)

func baseCmd() pushevent.Command {
	return pushevent.Command{
		Provider:       vcs.ProviderGitHub,
		InstallationID: "12345",
		RepoFullName:   "octo/nine",
		Ref:            "refs/heads/main",
		HeadSHA:        "abc123",
		PusherLogin:    "pusher",
		Forced:         false,
		DeliveryID:     "delivery-1",
	}
}

func TestExecute_Success(t *testing.T) {
	uc := pushevent.NewUseCase()
	_, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestExecute_RejectsMissingRepo(t *testing.T) {
	uc := pushevent.NewUseCase()
	cmd := baseCmd()
	cmd.RepoFullName = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing repo")
	}
}

func TestExecute_RejectsMissingRef(t *testing.T) {
	uc := pushevent.NewUseCase()
	cmd := baseCmd()
	cmd.Ref = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing ref")
	}
}
