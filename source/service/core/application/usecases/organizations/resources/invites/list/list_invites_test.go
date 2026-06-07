package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	listinvites "naokiagents/service/core/application/usecases/organizations/resources/invites/list"
	"naokiagents/service/core/application/usecases/testutil"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/domain/invite"
)

func TestExecute_Success(t *testing.T) {
	pending := []invite.InviteToken{
		{OrganizationID: "org-1", Email: "a@b.com", ExpiresAt: time.Now().Add(24 * time.Hour)},
		{OrganizationID: "org-1", Email: "c@d.com", ExpiresAt: time.Now().Add(48 * time.Hour)},
	}
	tokens := &testutil.MockInviteTokenRepository{
		ListPendingByOrganizationFn: func(_ context.Context, _ string) ([]invite.InviteToken, error) {
			return pending, nil
		},
	}
	uc := listinvites.NewUseCase(tokens)
	resp, err := uc.Execute(context.Background(), listinvites.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Invitations) != 2 {
		t.Fatalf("expected 2 invitations, got %d", len(resp.Invitations))
	}
}

func TestExecute_EmptyList(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		ListPendingByOrganizationFn: func(_ context.Context, _ string) ([]invite.InviteToken, error) {
			return []invite.InviteToken{}, nil
		},
	}
	uc := listinvites.NewUseCase(tokens)
	resp, err := uc.Execute(context.Background(), listinvites.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Invitations) != 0 {
		t.Fatalf("expected empty list, got %d", len(resp.Invitations))
	}
}

func TestExecute_MissingOrganizationID(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{}
	uc := listinvites.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), listinvites.Command{})
	if !errors.Is(err, orgcommand.ErrOrganizationIDRequired) {
		t.Fatalf("expected ErrOrganizationIDRequired, got %v", err)
	}
}

func TestExecute_RepositoryError(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		ListPendingByOrganizationFn: func(_ context.Context, _ string) ([]invite.InviteToken, error) {
			return nil, testutil.ErrTest
		},
	}
	uc := listinvites.NewUseCase(tokens)
	_, err := uc.Execute(context.Background(), listinvites.Command{OrganizationID: "org-1"})
	if !errors.Is(err, testutil.ErrTest) {
		t.Fatalf("expected wrapped repo error, got %v", err)
	}
}
