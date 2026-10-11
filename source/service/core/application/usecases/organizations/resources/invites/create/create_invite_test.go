package create_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/application/interfaces"
	sendemailenqueue "naokiagents/service/core/application/library/jobenqueue/sendemail"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	dominvite "naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/input"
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

func testOrg() input.CurrentOrganization {
	return currentorganization.New("org-1")
}

func newInviteUseCase(
	orgRls *testutil.MockOrgRoleRepository,
	tokens *testutil.MockInviteTokenRepository,
	dispatch interfaces.JobDispatchService,
	txMgr *testutil.MockTxManager,
	entitlements *testutil.MockEntitlementsService,
) *create.UseCase {
	if entitlements == nil {
		entitlements = &testutil.MockEntitlementsService{}
	}
	return create.NewUseCase(orgRls, tokens, dispatch, txMgr, testOrg(), entitlements, "https://app/callback/", "noreply@example.com")
}

func memberRoleRepo() *testutil.MockOrgRoleRepository {
	return &testutil.MockOrgRoleRepository{
		GetRoleByNameFn: func(_ context.Context, name string) (*organization.Role, error) {
			if name != "member" {
				return nil, nil
			}
			return &organization.Role{ID: "role-member", Name: "member"}, nil
		},
	}
}

func commitTx() (*testutil.MockTx, *testutil.MockTxManager) {
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	return tx, txMgr
}

func TestNewUseCase_PanicsWithoutCurrentOrganization(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	create.NewUseCase(nil, nil, nil, nil, nil, &testutil.MockEntitlementsService{}, "", "")
}

func TestNewUseCase_PanicsWithoutEntitlements(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	create.NewUseCase(nil, nil, nil, nil, testOrg(), nil, "", "")
}

func TestExecute_CreatesInviteToken(t *testing.T) {
	var created dominvite.InviteToken
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, tok dominvite.InviteToken) error {
			created = tok
			return nil
		},
	}
	_, txMgr := commitTx()
	ent := &testutil.MockEntitlementsService{}
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, ent)
	resp, err := uc.Execute(context.Background(), create.Command{
		Email: "invitee@example.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.Email != "invitee@example.com" {
		t.Fatalf("token = %#v", created)
	}
	if created.Token != dominvite.HashToken(resp.InviteToken) {
		t.Fatalf("stored token hash = %q, want %q", created.Token, dominvite.HashToken(resp.InviteToken))
	}
	if resp.InviteToken == "" || !strings.HasPrefix(resp.InviteURL, "https://app/callback/") {
		t.Fatalf("resp = %#v", resp)
	}
	if ent.CheckCount != 1 {
		t.Fatalf("Check count = %d, want 1", ent.CheckCount)
	}
	if ent.LastCheck.OrganizationID != "org-1" || ent.LastCheck.Feature != billing.FeatureSeats || ent.LastCheck.Requested != 1 || ent.LastCheck.SubjectID != "" {
		t.Fatalf("check = %#v", ent.LastCheck)
	}
}

func TestExecute_ChecksSeatsBeforeWrite(t *testing.T) {
	var order []string
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error {
			order = append(order, "write")
			return nil
		},
	}
	_, txMgr := commitTx()
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			order = append(order, "check")
			return nil
		},
	}
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, ent)
	if _, err := uc.Execute(context.Background(), create.Command{Email: "invitee@example.com"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(order) != 2 || order[0] != "check" || order[1] != "write" {
		t.Fatalf("order = %v, want [check write]", order)
	}
}

func TestExecute_ExactLimitAllowsInvite(t *testing.T) {
	created := false
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error {
			created = true
			return nil
		},
	}
	_, txMgr := commitTx()
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, &testutil.MockEntitlementsService{})
	if _, err := uc.Execute(context.Background(), create.Command{Email: "invitee@example.com"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !created {
		t.Fatal("expected token write at exact limit")
	}
}

func TestExecute_LimitReachedSkipsToken(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error {
			t.Fatal("Create must not run when seats are full")
			return nil
		},
	}
	_, txMgr := commitTx()
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return billing.LimitReached(billing.FeatureSeats, 1, 1)
		},
	}
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, ent)
	_, err := uc.Execute(context.Background(), create.Command{Email: "invitee@example.com"})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err = %v, want ErrLimitReached", err)
	}
}

func TestExecute_UnlimitedAllowsInvite(t *testing.T) {
	created := false
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error {
			created = true
			return nil
		},
	}
	_, txMgr := commitTx()
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return nil
		},
	}
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, ent)
	if _, err := uc.Execute(context.Background(), create.Command{Email: "invitee@example.com"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !created {
		t.Fatal("expected token write when unlimited")
	}
}

func TestExecute_CountFailureSkipsToken(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error {
			t.Fatal("Create must not run when count fails")
			return nil
		},
	}
	_, txMgr := commitTx()
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return errors.New("count failed")
		},
	}
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, ent)
	if _, err := uc.Execute(context.Background(), create.Command{Email: "invitee@example.com"}); err == nil {
		t.Fatal("expected count failure")
	}
}

func TestExecute_WriteFailurePreserved(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error {
			return errors.New("insert failed")
		},
	}
	_, txMgr := commitTx()
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, &testutil.MockEntitlementsService{})
	_, err := uc.Execute(context.Background(), create.Command{Email: "invitee@example.com"})
	if err == nil || !strings.Contains(err.Error(), "insert failed") {
		t.Fatalf("err = %v, want insert failed", err)
	}
}

func TestExecute_SoftSeatCheckDoesNotReserve(t *testing.T) {
	_, txMgr := commitTx()
	ent := &testutil.MockEntitlementsService{}
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error { return nil },
	}
	uc := newInviteUseCase(memberRoleRepo(), tokens, nil, txMgr, ent)
	if _, err := uc.Execute(context.Background(), create.Command{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), create.Command{Email: "b@example.com"}); err != nil {
		t.Fatal(err)
	}
	if ent.CheckCount != 2 {
		t.Fatalf("Check count = %d, want 2 (pending invites do not reserve seats)", ent.CheckCount)
	}
}

func TestExecute_EmptyOrganizationID(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error {
			t.Fatal("Create must not run")
			return nil
		},
	}
	_, txMgr := commitTx()
	uc := create.NewUseCase(memberRoleRepo(), tokens, nil, txMgr, currentorganization.New(""), &testutil.MockEntitlementsService{}, "https://app/callback/", "noreply@example.com")
	_, err := uc.Execute(context.Background(), create.Command{Email: "invitee@example.com"})
	if !errors.Is(err, orgcommand.ErrOrganizationIDRequired) {
		t.Fatalf("err = %v, want ErrOrganizationIDRequired", err)
	}
}

func TestExecute_EnqueuesEmailWithConfiguredFrom(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error { return nil },
	}
	_, txMgr := commitTx()
	dispatch := &fakeDispatch{}
	uc := create.NewUseCase(memberRoleRepo(), tokens, dispatch, txMgr, testOrg(), &testutil.MockEntitlementsService{}, "https://app/callback/", "notify@example.com")
	_, err := uc.Execute(context.Background(), create.Command{
		Email: "invitee@example.com",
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
	uc := create.NewUseCase(nil, nil, nil, nil, testOrg(), &testutil.MockEntitlementsService{}, "", "")
	_, err := uc.Execute(context.Background(), create.Command{})
	if !errors.Is(err, orgcommand.ErrEmailRequired) {
		t.Fatalf("expected ErrEmailRequired, got %v", err)
	}
}

type failingDispatch struct{}

func (failingDispatch) Enqueue(_ context.Context, _ ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	return nil, errors.New("queue unavailable")
}

func TestExecute_EnqueueFailureStillSucceeds(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		CreateFn: func(_ context.Context, _ dominvite.InviteToken) error { return nil },
	}
	_, txMgr := commitTx()
	uc := create.NewUseCase(memberRoleRepo(), tokens, failingDispatch{}, txMgr, testOrg(), &testutil.MockEntitlementsService{}, "https://app/callback/", "notify@example.com")
	resp, err := uc.Execute(context.Background(), create.Command{
		Email: "invitee@example.com",
	})
	if err != nil {
		t.Fatalf("expected success despite enqueue failure, got %v", err)
	}
	if resp.InviteToken == "" {
		t.Fatal("expected invite token in response")
	}
}
