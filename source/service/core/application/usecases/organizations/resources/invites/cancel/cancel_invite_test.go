package cancel_test

import (
	"context"
	"errors"
	"testing"

	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	"naokiagents/service/core/application/usecases/testutil"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	invitecommand "naokiagents/service/core/application/errors/invitecommand"
	dominvite "naokiagents/service/core/domain/invite"
)

func TestExecute_Success(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		DeletePendingByIDFn: func(_ context.Context, _, _ string) (bool, error) { return true, nil },
	}
	uc := cancelinvite.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), cancelinvite.Command{
		OrganizationID: "org-1",
		InviteID:       "inv-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_NotFound(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		DeletePendingByIDFn: func(_ context.Context, _, _ string) (bool, error) { return false, nil },
	}
	uc := cancelinvite.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), cancelinvite.Command{
		OrganizationID: "org-1",
		InviteID:       "inv-1",
	})
	if !errors.Is(err, dominvite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_MissingFields(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{}
	uc := cancelinvite.NewUseCase(tokens)

	_, err := uc.Execute(context.Background(), cancelinvite.Command{OrganizationID: "org-1"})
	if !errors.Is(err, invitecommand.ErrInviteIDRequired) {
		t.Fatalf("expected ErrInviteIDRequired, got %v", err)
	}

	_, err = uc.Execute(context.Background(), cancelinvite.Command{InviteID: "inv-1"})
	if !errors.Is(err, orgcommand.ErrOrganizationIDRequired) {
		t.Fatalf("expected ErrOrganizationIDRequired, got %v", err)
	}
}

func TestExecute_RepositoryError(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		DeletePendingByIDFn: func(_ context.Context, _, _ string) (bool, error) {
			return false, testutil.ErrTest
		},
	}
	uc := cancelinvite.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), cancelinvite.Command{
		OrganizationID: "org-1",
		InviteID:       "inv-1",
	})
	if !errors.Is(err, testutil.ErrTest) {
		t.Fatalf("expected wrapped repo error, got %v", err)
	}
}
