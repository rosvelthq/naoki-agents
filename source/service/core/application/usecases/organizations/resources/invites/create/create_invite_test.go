package create_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	"naokiagents/service/core/application/usecases/testutil"
	sendemailenqueue "naokiagents/service/core/application/library/jobenqueue/sendemail"
	dominvite "naokiagents/service/core/domain/invite"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/organization"
)

type fakeDispatch struct {
	lastReq sendemailenqueue.JobRequest
}

func (f *fakeDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	if len(reqs) == 1 {
		if req, ok := reqs[0].(sendemailenqueue.JobRequest); ok {
			f.lastReq = req
		}
	}
	return nil, nil
}

func TestExecute_CreatesInviteToken(t *testing.T) {
	var created dominvite.InviteToken
	orgRls := &testutil.MockOrgRoleRepository{
		GetRoleByNameFn: func(_ context.Context, name string) (*organization.Role, error) {
			if name != "member" {
				t.Fatalf("role name = %q", name)
			}
			return &organization.Role{ID: "role-member", Name: "member"}, nil
		},
	}
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, tok dominvite.InviteToken) error {
			created = tok
			return nil
		},
	}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	uc := create.NewUseCase(orgRls, tokens, nil, txMgr, "https://app/callback/", "noreply@example.com")
	resp, err := uc.Execute(context.Background(), create.Command{
		OrganizationID: "org-1",
		Email:          "invitee@example.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.OrganizationID != "org-1" || created.Email != "invitee@example.com" {
		t.Fatalf("token = %#v", created)
	}
	if resp.InviteToken == "" || !strings.HasPrefix(resp.InviteURL, "https://app/callback/") {
		t.Fatalf("resp = %#v", resp)
	}
}

func TestExecute_EnqueuesEmailWithConfiguredFrom(t *testing.T) {
	orgRls := &testutil.MockOrgRoleRepository{
		GetRoleByNameFn: func(_ context.Context, _ string) (*organization.Role, error) {
			return &organization.Role{ID: "role-member", Name: "member"}, nil
		},
	}
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error { return nil },
	}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	dispatch := &fakeDispatch{}
	uc := create.NewUseCase(orgRls, tokens, dispatch, txMgr, "https://app/callback/", "notify@example.com")
	_, err := uc.Execute(context.Background(), create.Command{
		OrganizationID: "org-1",
		Email:          "invitee@example.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dispatch.lastReq.From != "notify@example.com" {
		t.Fatalf("From = %q", dispatch.lastReq.From)
	}
	if dispatch.lastReq.To != "invitee@example.com" {
		t.Fatalf("To = %q", dispatch.lastReq.To)
	}
}

func TestExecute_MissingEmail(t *testing.T) {
	uc := create.NewUseCase(nil, nil, nil, nil, "", "")
	_, err := uc.Execute(context.Background(), create.Command{OrganizationID: "org-1"})
	if !errors.Is(err, orgcommand.ErrEmailRequired) {
		t.Fatalf("expected ErrEmailRequired, got %v", err)
	}
}

type failingDispatch struct{}

func (failingDispatch) Enqueue(_ context.Context, _ ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	return nil, errors.New("queue unavailable")
}

func TestExecute_EnqueueFailureStillSucceeds(t *testing.T) {
	orgRls := &testutil.MockOrgRoleRepository{
		GetRoleByNameFn: func(_ context.Context, _ string) (*organization.Role, error) {
			return &organization.Role{ID: "role-member", Name: "member"}, nil
		},
	}
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error { return nil },
	}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	uc := create.NewUseCase(orgRls, tokens, failingDispatch{}, txMgr, "https://app/callback/", "notify@example.com")
	resp, err := uc.Execute(context.Background(), create.Command{
		OrganizationID: "org-1",
		Email:          "invitee@example.com",
	})
	if err != nil {
		t.Fatalf("expected success despite enqueue failure, got %v", err)
	}
	if resp.InviteToken == "" {
		t.Fatal("expected invite token in response")
	}
}
