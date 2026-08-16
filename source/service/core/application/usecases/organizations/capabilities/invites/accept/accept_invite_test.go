package accept_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/organization"
)

func setupMocks() (*testutil.MockOrganizationRepository, *testutil.MockInviteTokenRepository, *testutil.MockTxManager, *testutil.MockTx) {
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn:    func(_ context.Context, _, _ string) (*organization.Member, error) { return nil, nil },
		AddMemberFn:    func(_ context.Context, _, _ string) error { return nil },
		UpdateMemberFn: func(_ context.Context, _ organization.Member) error { return nil },
	}
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) {
			return &invite.InviteToken{OrganizationID: "org-1", Email: "a@b.com",
				RoleID:    "role-1",
				ExpiresAt: time.Now().Add(24 * time.Hour),
				Used:      false,
			}, nil
		},
		MarkUsedFn: func(_ context.Context, _ string, _ string) (bool, error) { return true, nil },
	}
	tx := &testutil.MockTx{
		CommitFn:   func() error { return nil },
		RollbackFn: func() error { return nil },
	}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	return orgs, tokens, txMgr, tx
}

func newAcceptUseCase(orgs *testutil.MockOrganizationRepository, tokens *testutil.MockInviteTokenRepository, txMgr *testutil.MockTxManager, entitlements *testutil.MockEntitlementsService, billing *testutil.MockSubscriptionsService) *acceptinvite.UseCase {
	if entitlements == nil {
		entitlements = &testutil.MockEntitlementsService{}
	}
	if billing == nil {
		billing = &testutil.MockSubscriptionsService{}
	}
	return acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr, entitlements, billing)
}

func TestNewUseCase_PanicsWithoutEntitlements(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	acceptinvite.NewUseCase(nil, organizationinvite.NewService(nil), nil, nil, nil, &testutil.MockSubscriptionsService{})
}

func TestExecute_Success(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	resp, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.OrganizationID != "org-1" {
		t.Fatalf("org ID = %q", resp.OrganizationID)
	}
}

func TestExecute_ExpiredToken(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	tokens.GetByTokenFn = func(_ context.Context, _ string) (*invite.InviteToken, error) {
		return &invite.InviteToken{OrganizationID: "org-1", Email: "a@b.com",
			RoleID:    "role-1",
			ExpiresAt: time.Now().Add(-1 * time.Hour),
			Used:      false,
		}, nil
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err == nil {
		t.Fatal("expected error for expired token")
	}
}

func TestExecute_EmailCaseInsensitive(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	// Token email is "a@b.com"; command email is "A@B.COM"
	resp, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "A@B.COM",
	})
	if err != nil {
		t.Fatalf("email comparison should be case-insensitive: %v", err)
	}
	if resp.OrganizationID != "org-1" {
		t.Fatalf("org ID = %q", resp.OrganizationID)
	}
}

func TestExecute_EmailMismatchReturnsNotFound(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "other@b.com",
	})
	if !errors.Is(err, invite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_AlreadyMember(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.GetMemberFn = func(_ context.Context, _, _ string) (*organization.Member, error) {
		return &organization.Member{Status: "ACTIVE"}, nil
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if !errors.Is(err, organization.ErrAlreadyMember) {
		t.Fatalf("expected ErrAlreadyMember, got %v", err)
	}
}

func TestExecute_AlreadyInvited_UpgradesToActive(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	updateCalled := false
	orgs.GetMemberFn = func(_ context.Context, _, _ string) (*organization.Member, error) {
		return &organization.Member{Status: "INVITED"}, nil
	}
	orgs.AddMemberFn = func(_ context.Context, _, _ string) error {
		t.Fatal("AddMember should not be called for INVITED member")
		return nil
	}
	orgs.UpdateMemberFn = func(_ context.Context, m organization.Member) error {
		if m.Status != "ACTIVE" {
			t.Fatal("status should be upgraded to ACTIVE")
		}
		updateCalled = true
		return nil
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !updateCalled {
		t.Fatal("UpdateMember should have been called to upgrade status")
	}
}

func TestExecute_DisabledAccount(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.GetMemberFn = func(_ context.Context, _, _ string) (*organization.Member, error) {
		return &organization.Member{Status: "DISABLED"}, nil
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if !errors.Is(err, organization.ErrAccountDisabled) {
		t.Fatalf("expected ErrAccountDisabled, got %v", err)
	}
}

func TestExecute_TokenAlreadyUsed(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	tokens.GetByTokenFn = func(_ context.Context, _ string) (*invite.InviteToken, error) {
		return &invite.InviteToken{OrganizationID: "org-1", Email: "a@b.com",
			RoleID:    "role-1",
			ExpiresAt: time.Now().Add(24 * time.Hour),
			Used:      true,
		}, nil
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if !errors.Is(err, invite.ErrAlreadyUsed) {
		t.Fatalf("expected ErrAlreadyUsed, got %v", err)
	}
}

func TestExecute_RollbackOnFailure(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.AddMemberFn = func(_ context.Context, _, _ string) error {
		return errors.New("db error")
	}
	rolledBack := false
	tx := &testutil.MockTx{
		CommitFn:   func() error { return nil },
		RollbackFn: func() error { rolledBack = true; return nil },
	}
	txMgr.BeginFn = func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
		return ctx, tx, nil
	}

	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !rolledBack {
		t.Fatal("transaction should have been rolled back")
	}
}

func TestExecute_RollbackWhenSeatSyncEnqueueFails(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	rolledBack := false
	tx := &testutil.MockTx{
		CommitFn:   func() error { return nil },
		RollbackFn: func() error { rolledBack = true; return nil },
	}
	txMgr.BeginFn = func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
		return ctx, tx, nil
	}
	billing := &testutil.MockSubscriptionsService{
		QueueSeatSyncFn: func(context.Context, string) error { return errors.New("enqueue failed") },
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, nil, billing)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !rolledBack {
		t.Fatal("transaction should have been rolled back")
	}
}

func TestExecute_ChecksSeatsBeforeWrite(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	var order []string
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			order = append(order, "check")
			return nil
		},
	}
	tokens.MarkUsedFn = func(_ context.Context, _ string, _ string) (bool, error) {
		order = append(order, "write")
		return true, nil
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, ent, nil)
	if _, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token: "tok-1", AccountID: "a-1", AccountEmail: "a@b.com",
	}); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "check" || order[1] != "write" {
		t.Fatalf("order = %v, want [check write]", order)
	}
	if ent.LastCheck.OrganizationID != "org-1" || ent.LastCheck.Feature != billing.FeatureSeats || ent.LastCheck.Requested != 1 || ent.LastCheck.SubjectID != "" {
		t.Fatalf("check = %#v", ent.LastCheck)
	}
}

func TestExecute_LimitReachedSkipsMembership(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.AddMemberFn = func(_ context.Context, _, _ string) error {
		t.Fatal("AddMember must not run when seats are full")
		return nil
	}
	tokens.MarkUsedFn = func(_ context.Context, _ string, _ string) (bool, error) {
		t.Fatal("MarkUsed must not run when seats are full")
		return true, nil
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return billing.LimitReached(billing.FeatureSeats, 1, 1)
		},
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, ent, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token: "tok-1", AccountID: "a-1", AccountEmail: "a@b.com",
	})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err = %v, want ErrLimitReached", err)
	}
}

func TestExecute_CountFailureSkipsMembership(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	tokens.MarkUsedFn = func(_ context.Context, _ string, _ string) (bool, error) {
		t.Fatal("MarkUsed must not run when count fails")
		return true, nil
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return errors.New("count failed")
		},
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, ent, nil)
	if _, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token: "tok-1", AccountID: "a-1", AccountEmail: "a@b.com",
	}); err == nil {
		t.Fatal("expected count failure")
	}
}

func TestExecute_UnlimitedAllowsAccept(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error { return nil },
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, ent, nil)
	if _, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token: "tok-1", AccountID: "a-1", AccountEmail: "a@b.com",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestExecute_HardSeatCheckThenQueueSeatSync(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	synced := ""
	ent := &testutil.MockEntitlementsService{}
	subs := &testutil.MockSubscriptionsService{
		QueueSeatSyncFn: func(_ context.Context, organizationID string) error {
			synced = organizationID
			return nil
		},
	}
	uc := newAcceptUseCase(orgs, tokens, txMgr, ent, subs)
	if _, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token: "tok-1", AccountID: "a-1", AccountEmail: "a@b.com",
	}); err != nil {
		t.Fatal(err)
	}
	if ent.CheckCount != 1 || ent.LastCheck.Feature != billing.FeatureSeats {
		t.Fatalf("check = %#v count=%d", ent.LastCheck, ent.CheckCount)
	}
	if synced != "org-1" {
		t.Fatalf("QueueSeatSync org = %q", synced)
	}
}

func TestExecute_AlreadyMemberSkipsSeatCheck(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.GetMemberFn = func(_ context.Context, _, _ string) (*organization.Member, error) {
		return &organization.Member{Status: "ACTIVE"}, nil
	}
	ent := &testutil.MockEntitlementsService{}
	uc := newAcceptUseCase(orgs, tokens, txMgr, ent, nil)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token: "tok-1", AccountID: "a-1", AccountEmail: "a@b.com",
	})
	if !errors.Is(err, organization.ErrAlreadyMember) {
		t.Fatalf("expected ErrAlreadyMember, got %v", err)
	}
	if ent.CheckCount != 0 {
		t.Fatalf("Check count = %d, want 0", ent.CheckCount)
	}
}
