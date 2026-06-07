package preview_test

import (
	"context"
	"errors"
	"testing"
	"time"

	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
	"naokiagents/service/core/application/usecases/testutil"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	invitecommand "naokiagents/service/core/application/errors/invitecommand"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/organization"
)

func validToken() *invite.InviteToken {
	return &invite.InviteToken{
		OrganizationID: "org-1",
		Email:          "a@b.com",
		ExpiresAt:      time.Now().Add(24 * time.Hour),
		Used:           false,
	}
}

func validOrg() *organization.Organization {
	return &organization.Organization{ID: "org-1", Name: "Acme"}
}

func validCmd() previewinvite.Command {
	return previewinvite.Command{
		Token:        "tok-1",
		AccountID:    "acct-1",
		AccountEmail: "a@b.com",
	}
}

func TestExecute_Success(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) { return validToken(), nil },
	}
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Organization, error) { return validOrg(), nil },
	}
	uc := previewinvite.NewUseCase(organizationinvite.NewService(tokens), orgs)
	resp, err := uc.Execute(context.Background(), validCmd())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.OrganizationName != "Acme" {
		t.Fatalf("org name = %q", resp.OrganizationName)
	}
	if resp.Email != "a@b.com" {
		t.Fatalf("email = %q", resp.Email)
	}
}

func TestExecute_TokenRequired(t *testing.T) {
	uc := previewinvite.NewUseCase(organizationinvite.NewService(&testutil.MockInviteTokenRepository{}), &testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), previewinvite.Command{AccountID: "acct-1"})
	if !errors.Is(err, invitecommand.ErrTokenRequired) {
		t.Fatalf("expected ErrTokenRequired, got %v", err)
	}
}

func TestExecute_AuthRequired(t *testing.T) {
	uc := previewinvite.NewUseCase(organizationinvite.NewService(&testutil.MockInviteTokenRepository{}), &testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), previewinvite.Command{Token: "tok-1"})
	if !errors.Is(err, invite.ErrAuthRequired) {
		t.Fatalf("expected ErrAuthRequired, got %v", err)
	}
}

func TestExecute_EmailMismatchReturnsNotFound(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) { return validToken(), nil },
	}
	uc := previewinvite.NewUseCase(organizationinvite.NewService(tokens), &testutil.MockOrganizationRepository{})
	cmd := validCmd()
	cmd.AccountEmail = "other@b.com"
	_, err := uc.Execute(context.Background(), cmd)
	if !errors.Is(err, invite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_TokenNotFound(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) { return nil, nil },
	}
	uc := previewinvite.NewUseCase(organizationinvite.NewService(tokens), &testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), validCmd())
	if !errors.Is(err, invite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_AlreadyUsed(t *testing.T) {
	tok := validToken()
	tok.Used = true
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) { return tok, nil },
	}
	uc := previewinvite.NewUseCase(organizationinvite.NewService(tokens), &testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), validCmd())
	if !errors.Is(err, invite.ErrAlreadyUsed) {
		t.Fatalf("expected ErrAlreadyUsed, got %v", err)
	}
}

func TestExecute_Expired(t *testing.T) {
	tok := validToken()
	tok.ExpiresAt = time.Now().Add(-1 * time.Hour)
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) { return tok, nil },
	}
	uc := previewinvite.NewUseCase(organizationinvite.NewService(tokens), &testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), validCmd())
	if !errors.Is(err, invite.ErrExpired) {
		t.Fatalf("expected ErrExpired, got %v", err)
	}
}

func TestExecute_OrgNotFound(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) { return validToken(), nil },
	}
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Organization, error) { return nil, nil },
	}
	uc := previewinvite.NewUseCase(organizationinvite.NewService(tokens), orgs)
	_, err := uc.Execute(context.Background(), validCmd())
	if !errors.Is(err, invite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_TokenRepositoryError(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) {
			return nil, testutil.ErrTest
		},
	}
	uc := previewinvite.NewUseCase(organizationinvite.NewService(tokens), &testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), validCmd())
	if !errors.Is(err, testutil.ErrTest) {
		t.Fatalf("expected wrapped repo error, got %v", err)
	}
}
