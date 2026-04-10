package testutil

import (
	"context"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

// ---------------------------------------------------------------------------
// AuthProvider
// ---------------------------------------------------------------------------

type MockAuthProvider struct {
	SignupFn        func(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	LoginFn         func(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	RefreshTokenFn  func(ctx context.Context, refreshToken string) (*auth.Session, error)
	LogoutFn        func(ctx context.Context, accessToken string) error
	ValidateTokenFn func(ctx context.Context, token string) (*auth.Account, error)
}

func (m *MockAuthProvider) Signup(ctx context.Context, creds auth.Credentials) (*auth.Session, error) {
	return m.SignupFn(ctx, creds)
}
func (m *MockAuthProvider) Login(ctx context.Context, creds auth.Credentials) (*auth.Session, error) {
	return m.LoginFn(ctx, creds)
}
func (m *MockAuthProvider) RefreshToken(ctx context.Context, refreshToken string) (*auth.Session, error) {
	return m.RefreshTokenFn(ctx, refreshToken)
}
func (m *MockAuthProvider) Logout(ctx context.Context, accessToken string) error {
	return m.LogoutFn(ctx, accessToken)
}
func (m *MockAuthProvider) ValidateToken(ctx context.Context, token string) (*auth.Account, error) {
	return m.ValidateTokenFn(ctx, token)
}

// ---------------------------------------------------------------------------
// TxManager / Tx
// ---------------------------------------------------------------------------

type MockTx struct {
	CommitFn   func() error
	RollbackFn func() error
}

func (m *MockTx) Commit() error   { return m.CommitFn() }
func (m *MockTx) Rollback() error { return m.RollbackFn() }

type MockTxManager struct {
	BeginFn func(ctx context.Context) (context.Context, *MockTx, error)
}

func (m *MockTxManager) Begin(ctx context.Context) (context.Context, output.Tx, error) {
	return m.BeginFn(ctx)
}

// ---------------------------------------------------------------------------
// AccountRepository
// ---------------------------------------------------------------------------

type MockAccountRepository struct {
	CreateFn func(ctx context.Context, account auth.Account) error
}

func (m *MockAccountRepository) Create(ctx context.Context, account auth.Account) error {
	return m.CreateFn(ctx, account)
}

// ---------------------------------------------------------------------------
// OrganizationRepository
// ---------------------------------------------------------------------------

type MockOrganizationRepository struct {
	CreateFn         func(ctx context.Context, org organization.Organization) (string, error)
	AddMemberFn      func(ctx context.Context, accountID, organizationID string) error
	GetByAccountIDFn func(ctx context.Context, accountID string) (*organization.Organization, error)
}

func (m *MockOrganizationRepository) Create(ctx context.Context, org organization.Organization) (string, error) {
	return m.CreateFn(ctx, org)
}
func (m *MockOrganizationRepository) AddMember(ctx context.Context, accountID, organizationID string) error {
	return m.AddMemberFn(ctx, accountID, organizationID)
}
func (m *MockOrganizationRepository) GetByAccountID(ctx context.Context, accountID string) (*organization.Organization, error) {
	return m.GetByAccountIDFn(ctx, accountID)
}

// ---------------------------------------------------------------------------
// ProjectRepository
// ---------------------------------------------------------------------------

type MockProjectRepository struct {
	CreateFn             func(ctx context.Context, p project.Project) (string, error)
	GetByNameFn          func(ctx context.Context, organizationID, name string) (*project.Project, error)
	ListFn               func(ctx context.Context, organizationID string) ([]project.Summary, error)
	DeleteFn             func(ctx context.Context, organizationID, name string) error
	AddRepositoriesFn    func(ctx context.Context, repos []project.Repository) error
	ListRepositoriesFn   func(ctx context.Context, projectID string) ([]project.Repository, error)
	RemoveRepositoriesFn func(ctx context.Context, projectID string, refs []string) error
	AddIssTrackersFn     func(ctx context.Context, trackers []project.IssTracker) error
	ListIssTrackersFn    func(ctx context.Context, projectID string) ([]project.IssTracker, error)
	RemoveIssTrackersFn  func(ctx context.Context, projectID string, adapter, dashboardID string) error
	UpsertDirectivesFn   func(ctx context.Context, directives []project.Directive) error
	ListDirectivesFn     func(ctx context.Context, projectID string, kind *project.DirectiveKind) ([]project.Directive, error)
	RemoveDirectivesFn   func(ctx context.Context, projectID string, kind project.DirectiveKind, name string) error
}

func (m *MockProjectRepository) Create(ctx context.Context, p project.Project) (string, error) {
	return m.CreateFn(ctx, p)
}
func (m *MockProjectRepository) GetByName(ctx context.Context, organizationID, name string) (*project.Project, error) {
	return m.GetByNameFn(ctx, organizationID, name)
}
func (m *MockProjectRepository) List(ctx context.Context, organizationID string) ([]project.Summary, error) {
	return m.ListFn(ctx, organizationID)
}
func (m *MockProjectRepository) Delete(ctx context.Context, organizationID, name string) error {
	return m.DeleteFn(ctx, organizationID, name)
}
func (m *MockProjectRepository) AddRepositories(ctx context.Context, repos []project.Repository) error {
	return m.AddRepositoriesFn(ctx, repos)
}
func (m *MockProjectRepository) ListRepositories(ctx context.Context, projectID string) ([]project.Repository, error) {
	return m.ListRepositoriesFn(ctx, projectID)
}
func (m *MockProjectRepository) RemoveRepositories(ctx context.Context, projectID string, refs []string) error {
	return m.RemoveRepositoriesFn(ctx, projectID, refs)
}
func (m *MockProjectRepository) AddIssTrackers(ctx context.Context, trackers []project.IssTracker) error {
	return m.AddIssTrackersFn(ctx, trackers)
}
func (m *MockProjectRepository) ListIssTrackers(ctx context.Context, projectID string) ([]project.IssTracker, error) {
	return m.ListIssTrackersFn(ctx, projectID)
}
func (m *MockProjectRepository) RemoveIssTrackers(ctx context.Context, projectID string, adapter, dashboardID string) error {
	return m.RemoveIssTrackersFn(ctx, projectID, adapter, dashboardID)
}
func (m *MockProjectRepository) UpsertDirectives(ctx context.Context, directives []project.Directive) error {
	return m.UpsertDirectivesFn(ctx, directives)
}
func (m *MockProjectRepository) ListDirectives(ctx context.Context, projectID string, kind *project.DirectiveKind) ([]project.Directive, error) {
	return m.ListDirectivesFn(ctx, projectID, kind)
}
func (m *MockProjectRepository) RemoveDirectives(ctx context.Context, projectID string, kind project.DirectiveKind, name string) error {
	return m.RemoveDirectivesFn(ctx, projectID, kind, name)
}
