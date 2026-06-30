package cancel_test

import (
	"context"
	"errors"
	"testing"

	invitecommand "naokiagents/service/core/application/errors/invitecommand"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	"naokiagents/service/core/application/usecases/testutil"
	dominvite "naokiagents/service/core/domain/invite"
)

func TestExecute_Success(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		DeletePendingByIDFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
	}
	uc := cancelinvite.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), cancelinvite.Command{
		InviteID: "inv-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_NotFound(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		DeletePendingByIDFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
	}
	uc := cancelinvite.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), cancelinvite.Command{
		InviteID: "inv-1",
	})
	if !errors.Is(err, dominvite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_MissingFields(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{}
	uc := cancelinvite.NewUseCase(tokens)

	_, err := uc.Execute(context.Background(), cancelinvite.Command{})
	if !errors.Is(err, invitecommand.ErrInviteIDRequired) {
		t.Fatalf("expected ErrInviteIDRequired, got %v", err)
	}
}

func TestExecute_RepositoryError(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		DeletePendingByIDFn: func(_ context.Context, _ string) (bool, error) {
			return false, testutil.ErrTest
		},
	}
	uc := cancelinvite.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), cancelinvite.Command{
		InviteID: "inv-1",
	})
	if !errors.Is(err, testutil.ErrTest) {
		t.Fatalf("expected wrapped repo error, got %v", err)
	}
}
