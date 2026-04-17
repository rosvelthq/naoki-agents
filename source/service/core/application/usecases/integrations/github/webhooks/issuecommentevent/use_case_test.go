package issuecommentevent_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/integrations/github/webhooks/issuecommentevent"
	"naokiagents/service/core/domain/vcs"
)

func baseCmd() issuecommentevent.Command {
	return issuecommentevent.Command{
		Action:         "created",
		Provider:       vcs.ProviderGitHub,
		InstallationID: "12345",
		RepoFullName:   "octo/nine",
		IssueNumber:    7,
		CommentID:      999,
		CommentBody:    "hello",
		CommenterLogin: "commenter",
		CreatedAt:      time.Unix(0, 0).UTC(),
		DeliveryID:     "delivery-1",
	}
}

func TestExecute_Success(t *testing.T) {
	uc := issuecommentevent.NewUseCase()
	_, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestExecute_RejectsMissingRequired(t *testing.T) {
	uc := issuecommentevent.NewUseCase()
	for _, tc := range []struct {
		name   string
		mutate func(*issuecommentevent.Command)
	}{
		{"repo", func(c *issuecommentevent.Command) { c.RepoFullName = "" }},
		{"issue", func(c *issuecommentevent.Command) { c.IssueNumber = 0 }},
		{"comment", func(c *issuecommentevent.Command) { c.CommentID = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := baseCmd()
			tc.mutate(&cmd)
			if _, err := uc.Execute(context.Background(), cmd); err == nil {
				t.Fatalf("expected error for missing %s", tc.name)
			}
		})
	}
}
