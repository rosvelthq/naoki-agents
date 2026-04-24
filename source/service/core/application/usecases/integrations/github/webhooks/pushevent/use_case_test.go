package pushevent_test

import (
	"context"
	"errors"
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
	uc := pushevent.NewUseCase(nil)
	_, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestExecute_RejectsMissingRepo(t *testing.T) {
	uc := pushevent.NewUseCase(nil)
	cmd := baseCmd()
	cmd.RepoFullName = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing repo")
	}
}

func TestExecute_RejectsMissingRef(t *testing.T) {
	uc := pushevent.NewUseCase(nil)
	cmd := baseCmd()
	cmd.Ref = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing ref")
	}
}

type stubDispatcher struct {
	calls int
	err   error
}

func (s *stubDispatcher) Dispatch(ctx context.Context, cmd pushevent.Command) error {
	_ = ctx
	_ = cmd
	s.calls++
	return s.err
}

func TestExecute_UsesDispatcherWhenSet(t *testing.T) {
	d := &stubDispatcher{}
	uc := pushevent.NewUseCase(d)
	if _, err := uc.Execute(context.Background(), baseCmd()); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if d.calls != 1 {
		t.Fatalf("dispatcher calls: want1 got %d", d.calls)
	}
}

func TestExecute_PropagatesDispatcherError(t *testing.T) {
	want := errors.New("boom")
	d := &stubDispatcher{err: want}
	uc := pushevent.NewUseCase(d)
	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, want) {
		t.Fatalf("want %v, got %v", want, err)
	}
}
