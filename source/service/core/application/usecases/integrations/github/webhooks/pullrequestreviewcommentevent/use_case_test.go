package pullrequestreviewcommentevent_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewcommentevent"
	"naokiagents/service/core/domain/vcs"
)

func baseCmd() pullrequestreviewcommentevent.Command {
	return pullrequestreviewcommentevent.Command{
		Action:         "created",
		Provider:       vcs.ProviderGitHub,
		InstallationID: "12345",
		RepoFullName:   "octo/nine",
		PRNumber:       42,
		CommentID:      555,
		CommentBody:    "nit",
		CommenterLogin: "commenter",
		CreatedAt:      time.Unix(0, 0).UTC(),
		DeliveryID:     "delivery-1",
	}
}

func TestExecute_Success(t *testing.T) {
	uc := pullrequestreviewcommentevent.NewUseCase()
	_, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestExecute_RejectsMissingRequired(t *testing.T) {
	uc := pullrequestreviewcommentevent.NewUseCase()
	for _, tc := range []struct {
		name   string
		mutate func(*pullrequestreviewcommentevent.Command)
	}{
		{"repo", func(c *pullrequestreviewcommentevent.Command) { c.RepoFullName = "" }},
		{"pr", func(c *pullrequestreviewcommentevent.Command) { c.PRNumber = 0 }},
		{"comment", func(c *pullrequestreviewcommentevent.Command) { c.CommentID = 0 }},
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
