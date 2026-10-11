package create_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/application/usecases/testutil"
	create "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/vcs"
)

type fakeJobDispatch struct {
	calls []naokifileenqueue.JobRequest
	err   error
}

func (f *fakeJobDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	for _, req := range reqs {
		if n, ok := req.(naokifileenqueue.JobRequest); ok {
			f.calls = append(f.calls, n)
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return []job.Job{{ID: "job-1"}}, nil
}

type fixture struct {
	projects      *testutil.MockProjectRepository
	installations *testutil.MockVCSInstallationRepository
	identities    *testutil.MockVCSUserIdentityRepository
	client        *testutil.MockVCSUserOAuthClient
	repos         *testutil.MockVCSRepositoryRepository
	links         *testutil.MockVCSRepositoryLinkRepository
	tx            *testutil.MockTx
	txMgr         *testutil.MockTxManager
	enqueue       *fakeJobDispatch
	entitlements  *testutil.MockEntitlementsService
	naokifiles    *testutil.MockNaokifileRepository
	useCase       *create.UseCase
}

func newFixture() *fixture {
	f := &fixture{
		projects: &testutil.MockProjectRepository{
			GetByIDFn: func(_ context.Context, projectID string) (*project.Project, error) {
				if projectID == "proj-1" {
					return &project.Project{ID: "proj-1", OrganizationID: "org-1"}, nil
				}
				return nil, nil
			},
		},
		installations: &testutil.MockVCSInstallationRepository{
			GetByInstallationRIDFn: func(_ context.Context, _ vcs.ProviderKind, ext string) (*vcs.Installation, error) {
				if ext == "99" {
					return &vcs.Installation{ID: "inst-row-1", Provider: vcs.ProviderGitHub, InstallationRID: "99"}, nil
				}
				return nil, nil
			},
		},
		identities: &testutil.MockVCSUserIdentityRepository{
			GetByAccountFn: func(_ context.Context, accountID string, _ vcs.ProviderKind) (*vcs.UserIdentity, error) {
				if accountID == "user-1" {
					return &vcs.UserIdentity{ID: "ident-1", AccountID: "user-1", AccessToken: "tok"}, nil
				}
				return nil, nil
			},
		},
		client: &testutil.MockVCSUserOAuthClient{
			ListUserInstallationsFn: func(_ context.Context, _ string) ([]vcs.Installation, error) {
				return []vcs.Installation{
					{InstallationRID: "99", AccountRID: 42, AccountLogin: "acme", AccountType: vcs.AccountTypeOrganization, Status: vcs.InstallationStatusActive},
				}, nil
			},
			ListInstallationRepositoriesFn: func(_ context.Context, _, extID string) ([]vcs.InstallationRepo, error) {
				if extID != "99" {
					return nil, errors.New("unexpected installation id")
				}
				return []vcs.InstallationRepo{
					{RepoID: 10, FullName: "acme/one", DefaultBranch: "main", Admin: true},
					{RepoID: 11, FullName: "acme/two", DefaultBranch: "main", Admin: false},
				}, nil
			},
		},
		repos: &testutil.MockVCSRepositoryRepository{
			UpsertFn: func(_ context.Context, r vcs.Repository) (*vcs.Repository, error) {
				out := r
				out.ID = "repo-" + r.FullName
				return &out, nil
			},
		},
		links: &testutil.MockVCSRepositoryLinkRepository{
			ExistsByProjectAndRepositoryFn: func(context.Context, string, string) (bool, error) { return false, nil },
			CreateFn: func(_ context.Context, link vcs.RepositoryLink) (string, error) {
				return "link-" + link.RepositoryID, nil
			},
		},
	}
	f.tx = &testutil.MockTx{
		CommitFn:   func() error { return nil },
		RollbackFn: func() error { return nil },
	}
	f.txMgr = &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, f.tx, nil
		},
	}
	f.enqueue = &fakeJobDispatch{}
	f.entitlements = &testutil.MockEntitlementsService{}
	f.naokifiles = &testutil.MockNaokifileRepository{}
	tokens := &testutil.MockVCSUserTokenService{
		AccessTokenFn: func(ctx context.Context, accountID string) (string, error) {
			ident, err := f.identities.GetByAccount(ctx, accountID, vcs.ProviderGitHub)
			if err != nil {
				return "", err
			}
			if ident == nil {
				return "", interfaces.ErrVCSUserNotConnected
			}
			return ident.AccessToken, nil
		},
	}
	f.useCase = create.NewUseCase(tokens, f.client, f.installations, f.projects, f.repos, f.links, f.txMgr, f.enqueue, broadcastutil.NoopBroadcast, f.entitlements, f.naokifiles)
	return f
}

func baseCmd() create.Command {
	return create.Command{
		UserID:                 "user-1",
		ProjectID:              "proj-1",
		ExternalInstallationID: "99",
		RepoID:                 10,
	}
}

func TestExecute_HappyPath(t *testing.T) {
	f := newFixture()
	resp, err := f.useCase.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.RepoFullName != "acme/one" || resp.InstallationID != "inst-row-1" || resp.LinkID != "link-repo-acme/one" {
		t.Errorf("unexpected response: %+v", resp)
	}
	if len(f.enqueue.calls) != 1 {
		t.Fatalf("expected 1 enqueue, got %d", len(f.enqueue.calls))
	}
	if f.enqueue.calls[0].RepositoryID != "repo-acme/one" {
		t.Errorf("enqueue repo id = %q", f.enqueue.calls[0].RepositoryID)
	}
}

func TestExecute_EnqueueFailureRollsBack(t *testing.T) {
	f := newFixture()
	f.enqueue.err = errors.New("queue boom")
	rolled := false
	f.tx.RollbackFn = func() error { rolled = true; return nil }
	committed := false
	f.tx.CommitFn = func() error { committed = true; return nil }
	if _, err := f.useCase.Execute(context.Background(), baseCmd()); err == nil {
		t.Fatal("expected enqueue failure to surface")
	}
	if !rolled {
		t.Error("expected rollback on enqueue failure")
	}
	if committed {
		t.Error("expected no commit on enqueue failure")
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	f := newFixture()
	f.projects.GetByIDFn = func(_ context.Context, _ string) (*project.Project, error) {
		return nil, nil
	}
	if _, err := f.useCase.Execute(context.Background(), baseCmd()); !errors.Is(err, create.ErrProjectNotFound) {
		t.Fatalf("want ErrProjectNotFound, got %v", err)
	}
}

func TestExecute_UnknownInstallation(t *testing.T) {
	f := newFixture()
	cmd := baseCmd()
	cmd.ExternalInstallationID = "999"
	if _, err := f.useCase.Execute(context.Background(), cmd); !errors.Is(err, create.ErrInstallationUnknown) {
		t.Fatalf("want ErrInstallationUnknown, got %v", err)
	}
}

func TestExecute_UserMissingIdentity(t *testing.T) {
	f := newFixture()
	cmd := baseCmd()
	cmd.UserID = "user-without-oauth"
	if _, err := f.useCase.Execute(context.Background(), cmd); !errors.Is(err, create.ErrNoIdentity) {
		t.Fatalf("want ErrNoIdentity, got %v", err)
	}
}

func TestExecute_RepoNotVisibleToUser(t *testing.T) {
	f := newFixture()
	cmd := baseCmd()
	cmd.RepoID = 999 // not returned by the mocked installation list
	if _, err := f.useCase.Execute(context.Background(), cmd); !errors.Is(err, create.ErrRepoNotLinkable) {
		t.Fatalf("want ErrRepoNotLinkable, got %v", err)
	}
}

func TestExecute_PermissionTooLowWhenRequireAdmin(t *testing.T) {
	f := newFixture()
	cmd := baseCmd()
	cmd.RepoID = 11 // admin=false
	cmd.RequireAdmin = true
	if _, err := f.useCase.Execute(context.Background(), cmd); !errors.Is(err, create.ErrPermissionTooLow) {
		t.Fatalf("want ErrPermissionTooLow, got %v", err)
	}
}

func TestExecute_AlreadyLinked(t *testing.T) {
	f := newFixture()
	f.links.ExistsByProjectAndRepositoryFn = func(context.Context, string, string) (bool, error) { return true, nil }
	if _, err := f.useCase.Execute(context.Background(), baseCmd()); !errors.Is(err, create.ErrAlreadyLinked) {
		t.Fatalf("want ErrAlreadyLinked, got %v", err)
	}
}

func TestExecute_BackfillsMissingInstallationFromOAuth(t *testing.T) {
	f := newFixture()
	// Empty catalog — simulates a DB reset where the install webhook row is gone
	// but the App is still installed on GitHub.
	f.installations.GetByInstallationRIDFn = func(context.Context, vcs.ProviderKind, string) (*vcs.Installation, error) {
		return nil, nil
	}
	var upsertCalled bool
	f.installations.UpsertFn = func(_ context.Context, inst vcs.Installation) (string, error) {
		upsertCalled = true
		if inst.InstallationRID != "99" || inst.Provider != vcs.ProviderGitHub {
			t.Errorf("unexpected upsert payload: %+v", inst)
		}
		return "inst-row-1", nil
	}
	resp, err := f.useCase.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !upsertCalled {
		t.Error("expected Upsert to be called on cache miss")
	}
	if resp.InstallationID != "inst-row-1" {
		t.Errorf("unexpected installation id: %s", resp.InstallationID)
	}
}

func TestExecute_RequireAdminAllowsAdmin(t *testing.T) {
	f := newFixture()
	cmd := baseCmd()
	cmd.RequireAdmin = true
	// RepoID 10 is admin=true in the fixture, so this should still succeed.
	if _, err := f.useCase.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestNewUseCase_PanicsWithoutEntitlements(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	create.NewUseCase(nil, nil, nil, nil, nil, nil, nil, nil, broadcastutil.NoopBroadcast, nil, nil)
}

func TestExecute_ChecksRepositoriesBeforeWrite(t *testing.T) {
	f := newFixture()
	var order []string
	f.entitlements.CheckFn = func(context.Context, interfaces.EntitlementCheck) error {
		order = append(order, "check")
		return nil
	}
	f.links.CreateFn = func(_ context.Context, link vcs.RepositoryLink) (string, error) {
		order = append(order, "write")
		return "link-" + link.RepositoryID, nil
	}
	if _, err := f.useCase.Execute(context.Background(), baseCmd()); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "check" || order[1] != "write" {
		t.Fatalf("order = %v, want [check write]", order)
	}
	if f.entitlements.LastCheck.OrganizationID != "org-1" || f.entitlements.LastCheck.Feature != billing.FeatureRepositories || f.entitlements.LastCheck.Requested != 1 || f.entitlements.LastCheck.SubjectID != "" {
		t.Fatalf("check = %#v", f.entitlements.LastCheck)
	}
}

func TestExecute_LimitReachedSkipsLink(t *testing.T) {
	f := newFixture()
	f.links.CreateFn = func(_ context.Context, _ vcs.RepositoryLink) (string, error) {
		t.Fatal("Create must not run when repositories are full")
		return "", nil
	}
	f.entitlements.CheckFn = func(context.Context, interfaces.EntitlementCheck) error {
		return billing.LimitReached(billing.FeatureRepositories, 1, 1)
	}
	_, err := f.useCase.Execute(context.Background(), baseCmd())
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err = %v, want ErrLimitReached", err)
	}
}

func TestExecute_CountFailureSkipsLink(t *testing.T) {
	f := newFixture()
	f.links.CreateFn = func(_ context.Context, _ vcs.RepositoryLink) (string, error) {
		t.Fatal("Create must not run when count fails")
		return "", nil
	}
	f.entitlements.CheckFn = func(context.Context, interfaces.EntitlementCheck) error {
		return errors.New("count failed")
	}
	if _, err := f.useCase.Execute(context.Background(), baseCmd()); err == nil {
		t.Fatal("expected count failure")
	}
}

func TestExecute_UnlimitedAllowsLink(t *testing.T) {
	f := newFixture()
	f.entitlements.CheckFn = func(context.Context, interfaces.EntitlementCheck) error { return nil }
	if _, err := f.useCase.Execute(context.Background(), baseCmd()); err != nil {
		t.Fatal(err)
	}
}

func TestExecute_AlreadyLinkedSkipsQuota(t *testing.T) {
	f := newFixture()
	f.links.ExistsByProjectAndRepositoryFn = func(context.Context, string, string) (bool, error) { return true, nil }
	if _, err := f.useCase.Execute(context.Background(), baseCmd()); !errors.Is(err, create.ErrAlreadyLinked) {
		t.Fatalf("want ErrAlreadyLinked, got %v", err)
	}
	if f.entitlements.CheckCount != 0 {
		t.Fatalf("Check count = %d, want 0", f.entitlements.CheckCount)
	}
}
