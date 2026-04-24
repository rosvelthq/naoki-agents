package workers_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/integrations/github/webhooks/pushevent"
	"naokiagents/service/core/application/workers"
	"naokiagents/service/core/domain/vcs"
)

func TestGitHubPushQueue_DispatchFullReturnsError(t *testing.T) {
	q, ch := workers.NewGitHubPushQueue(1)
	ctx := context.Background()
	cmd := pushevent.Command{
		Provider:     vcs.ProviderGitHub,
		RepoFullName: "o/r",
		Ref:          "refs/heads/main",
		DeliveryID:   "d1",
	}
	if err := q.Dispatch(ctx, cmd); err != nil {
		t.Fatalf("first dispatch: %v", err)
	}
	err := q.Dispatch(ctx, cmd)
	if !errors.Is(err, workers.ErrPushQueueFull) {
		t.Fatalf("want ErrPushQueueFull, got %v", err)
	}
	<-ch
}

func TestGitHubPushQueue_DispatchRespectsContext(t *testing.T) {
	q, _ := workers.NewGitHubPushQueue(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd := pushevent.Command{RepoFullName: "o/r", Ref: "refs/heads/main", DeliveryID: "d1"}
	if err := q.Dispatch(ctx, cmd); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}
