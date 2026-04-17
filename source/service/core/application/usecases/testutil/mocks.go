package testutil

import (
	"context"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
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
	ExistsFn func(ctx context.Context, id string) (bool, error)
}

func (m *MockAccountRepository) Create(ctx context.Context, account auth.Account) error {
	return m.CreateFn(ctx, account)
}
func (m *MockAccountRepository) Exists(ctx context.Context, id string) (bool, error) {
	if m.ExistsFn != nil {
		return m.ExistsFn(ctx, id)
	}
	return false, nil
}

// ---------------------------------------------------------------------------
// OrganizationRepository
// ---------------------------------------------------------------------------

type MockOrganizationRepository struct {
	CreateFn        func(ctx context.Context, org organization.Organization) (string, error)
	AddMemberFn     func(ctx context.Context, accountID, organizationID string) error
	IsMemberFn      func(ctx context.Context, accountID, organizationID string) (bool, error)
	ListByAccountFn func(ctx context.Context, accountID string) ([]organization.Organization, error)
}

func (m *MockOrganizationRepository) Create(ctx context.Context, org organization.Organization) (string, error) {
	return m.CreateFn(ctx, org)
}
func (m *MockOrganizationRepository) AddMember(ctx context.Context, accountID, organizationID string) error {
	return m.AddMemberFn(ctx, accountID, organizationID)
}
func (m *MockOrganizationRepository) IsMember(ctx context.Context, accountID, organizationID string) (bool, error) {
	if m.IsMemberFn != nil {
		return m.IsMemberFn(ctx, accountID, organizationID)
	}
	return true, nil
}
func (m *MockOrganizationRepository) ListByAccount(ctx context.Context, accountID string) ([]organization.Organization, error) {
	if m.ListByAccountFn != nil {
		return m.ListByAccountFn(ctx, accountID)
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// ProjectRepository
// ---------------------------------------------------------------------------

type MockProjectRepository struct {
	CreateFn             func(ctx context.Context, p project.Project) (string, error)
	GetByIDFn            func(ctx context.Context, organizationID, projectID string) (*project.Project, error)
	ListFn               func(ctx context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error)
	DeleteFn             func(ctx context.Context, organizationID, projectID string) error
	AddRepositoriesFn    func(ctx context.Context, repos []project.Repository) error
	ListRepositoriesFn   func(ctx context.Context, projectID string, offset, limit int) ([]project.Repository, int, error)
	RemoveRepositoriesFn func(ctx context.Context, projectID string, refs []string) error
	UpsertDirectivesFn   func(ctx context.Context, directives []project.Directive) error
	ListDirectivesFn     func(ctx context.Context, projectID string, kind *project.DirectiveKind, offset, limit int) ([]project.Directive, int, error)
	RemoveDirectiveFn    func(ctx context.Context, projectID, directiveID string) error
}

func (m *MockProjectRepository) Create(ctx context.Context, p project.Project) (string, error) {
	return m.CreateFn(ctx, p)
}
func (m *MockProjectRepository) GetByID(ctx context.Context, organizationID, projectID string) (*project.Project, error) {
	return m.GetByIDFn(ctx, organizationID, projectID)
}
func (m *MockProjectRepository) List(ctx context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error) {
	return m.ListFn(ctx, organizationID, offset, limit)
}
func (m *MockProjectRepository) Delete(ctx context.Context, organizationID, projectID string) error {
	return m.DeleteFn(ctx, organizationID, projectID)
}
func (m *MockProjectRepository) AddRepositories(ctx context.Context, repos []project.Repository) error {
	return m.AddRepositoriesFn(ctx, repos)
}
func (m *MockProjectRepository) ListRepositories(ctx context.Context, projectID string, offset, limit int) ([]project.Repository, int, error) {
	return m.ListRepositoriesFn(ctx, projectID, offset, limit)
}
func (m *MockProjectRepository) RemoveRepositories(ctx context.Context, projectID string, refs []string) error {
	return m.RemoveRepositoriesFn(ctx, projectID, refs)
}
func (m *MockProjectRepository) UpsertDirectives(ctx context.Context, directives []project.Directive) error {
	return m.UpsertDirectivesFn(ctx, directives)
}
func (m *MockProjectRepository) ListDirectives(ctx context.Context, projectID string, kind *project.DirectiveKind, offset, limit int) ([]project.Directive, int, error) {
	return m.ListDirectivesFn(ctx, projectID, kind, offset, limit)
}
func (m *MockProjectRepository) RemoveDirective(ctx context.Context, projectID, directiveID string) error {
	return m.RemoveDirectiveFn(ctx, projectID, directiveID)
}

// ---------------------------------------------------------------------------
// TicketTrackerRepository
// ---------------------------------------------------------------------------

type MockTicketTrackerRepository struct {
	CreateFn             func(ctx context.Context, t tickettracker.TicketTracker) (string, error)
	GetByIDFn            func(ctx context.Context, id string) (*tickettracker.TicketTracker, error)
	ListByOrganizationFn func(ctx context.Context, organizationID string, offset, limit int) ([]tickettracker.TicketTracker, int, error)
	DeleteFn             func(ctx context.Context, id string) error
}

func (m *MockTicketTrackerRepository) Create(ctx context.Context, t tickettracker.TicketTracker) (string, error) {
	return m.CreateFn(ctx, t)
}
func (m *MockTicketTrackerRepository) GetByID(ctx context.Context, id string) (*tickettracker.TicketTracker, error) {
	return m.GetByIDFn(ctx, id)
}
func (m *MockTicketTrackerRepository) ListByOrganization(ctx context.Context, organizationID string, offset, limit int) ([]tickettracker.TicketTracker, int, error) {
	return m.ListByOrganizationFn(ctx, organizationID, offset, limit)
}
func (m *MockTicketTrackerRepository) Delete(ctx context.Context, id string) error {
	return m.DeleteFn(ctx, id)
}

// ---------------------------------------------------------------------------
// TicketRepository
// ---------------------------------------------------------------------------

type MockTicketRepository struct {
	CreateFn         func(ctx context.Context, t ticket.Ticket) (string, error)
	GetByIDFn        func(ctx context.Context, id string) (*ticket.Ticket, error)
	UpdateFn         func(ctx context.Context, t ticket.Ticket) error
	DeleteFn         func(ctx context.Context, id string) error
	ListByTrackerFn  func(ctx context.Context, ticketTrackerID string, offset, limit int) ([]ticket.Ticket, int, error)
	AddLabelFn       func(ctx context.Context, ticketID, label string) error
	RemoveLabelFn    func(ctx context.Context, ticketID, label string) error
	ListLabelsFn     func(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Label, int, error)
	AddRelationFn    func(ctx context.Context, r ticket.Relation) (string, error)
	RemoveRelationFn func(ctx context.Context, id string) error
	ListRelationsFn  func(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Relation, int, error)
	ListChildrenFn   func(ctx context.Context, parentID string) ([]ticket.Relation, error)
	ListBlockersFn   func(ctx context.Context, ticketID string) ([]ticket.Relation, error)
	ListBlockedByFn  func(ctx context.Context, ticketID string) ([]ticket.Relation, error)
	CreateThreadFn   func(ctx context.Context, t ticket.Thread) (string, error)
	ListThreadsFn    func(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error)
	CreateMessageFn  func(ctx context.Context, m ticket.Message) (string, error)
	ListMessagesFn   func(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error)
}

func (m *MockTicketRepository) Create(ctx context.Context, t ticket.Ticket) (string, error) {
	return m.CreateFn(ctx, t)
}
func (m *MockTicketRepository) GetByID(ctx context.Context, id string) (*ticket.Ticket, error) {
	return m.GetByIDFn(ctx, id)
}
func (m *MockTicketRepository) Update(ctx context.Context, t ticket.Ticket) error {
	return m.UpdateFn(ctx, t)
}
func (m *MockTicketRepository) Delete(ctx context.Context, id string) error {
	return m.DeleteFn(ctx, id)
}
func (m *MockTicketRepository) ListByTracker(ctx context.Context, ticketTrackerID string, offset, limit int) ([]ticket.Ticket, int, error) {
	return m.ListByTrackerFn(ctx, ticketTrackerID, offset, limit)
}
func (m *MockTicketRepository) AddLabel(ctx context.Context, ticketID, label string) error {
	return m.AddLabelFn(ctx, ticketID, label)
}
func (m *MockTicketRepository) RemoveLabel(ctx context.Context, ticketID, label string) error {
	return m.RemoveLabelFn(ctx, ticketID, label)
}
func (m *MockTicketRepository) ListLabels(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Label, int, error) {
	return m.ListLabelsFn(ctx, ticketID, offset, limit)
}
func (m *MockTicketRepository) AddRelation(ctx context.Context, r ticket.Relation) (string, error) {
	return m.AddRelationFn(ctx, r)
}
func (m *MockTicketRepository) RemoveRelation(ctx context.Context, id string) error {
	return m.RemoveRelationFn(ctx, id)
}
func (m *MockTicketRepository) ListRelations(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Relation, int, error) {
	return m.ListRelationsFn(ctx, ticketID, offset, limit)
}
func (m *MockTicketRepository) ListChildren(ctx context.Context, parentID string) ([]ticket.Relation, error) {
	return m.ListChildrenFn(ctx, parentID)
}
func (m *MockTicketRepository) ListBlockers(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	return m.ListBlockersFn(ctx, ticketID)
}
func (m *MockTicketRepository) ListBlockedBy(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	if m.ListBlockedByFn == nil {
		return nil, nil
	}
	return m.ListBlockedByFn(ctx, ticketID)
}
func (m *MockTicketRepository) CreateThread(ctx context.Context, t ticket.Thread) (string, error) {
	return m.CreateThreadFn(ctx, t)
}
func (m *MockTicketRepository) ListThreads(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error) {
	return m.ListThreadsFn(ctx, ticketID, offset, limit)
}
func (m *MockTicketRepository) CreateMessage(ctx context.Context, msg ticket.Message) (string, error) {
	return m.CreateMessageFn(ctx, msg)
}
func (m *MockTicketRepository) ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
	return m.ListMessagesFn(ctx, threadID, offset, limit)
}

// ---------------------------------------------------------------------------
// VCSInstallationRepository
// ---------------------------------------------------------------------------

type MockVCSInstallationRepository struct {
	UpsertFn          func(ctx context.Context, inst vcs.Installation) (string, error)
	GetByIDFn         func(ctx context.Context, id string) (*vcs.Installation, error)
	GetByExternalIDFn func(ctx context.Context, provider vcs.ProviderKind, externalID string) (*vcs.Installation, error)
	RemoveFn          func(ctx context.Context, id string) error
}

func (m *MockVCSInstallationRepository) Upsert(ctx context.Context, inst vcs.Installation) (string, error) {
	return m.UpsertFn(ctx, inst)
}
func (m *MockVCSInstallationRepository) GetByID(ctx context.Context, id string) (*vcs.Installation, error) {
	return m.GetByIDFn(ctx, id)
}
func (m *MockVCSInstallationRepository) GetByExternalID(ctx context.Context, provider vcs.ProviderKind, externalID string) (*vcs.Installation, error) {
	return m.GetByExternalIDFn(ctx, provider, externalID)
}
func (m *MockVCSInstallationRepository) Remove(ctx context.Context, id string) error {
	return m.RemoveFn(ctx, id)
}

// ---------------------------------------------------------------------------
// VCSAppClient
// ---------------------------------------------------------------------------

type MockVCSAppClient struct {
	GetInstallationFn func(ctx context.Context, externalID string) (*vcs.Installation, error)
}

func (m *MockVCSAppClient) GetInstallation(ctx context.Context, externalID string) (*vcs.Installation, error) {
	return m.GetInstallationFn(ctx, externalID)
}

// ---------------------------------------------------------------------------
// InstallStateSigner
// ---------------------------------------------------------------------------

type MockInstallStateSigner struct {
	SignFn   func(ctx context.Context, payload output.InstallStatePayload) (string, error)
	VerifyFn func(ctx context.Context, token string) (*output.InstallStatePayload, error)
}

func (m *MockInstallStateSigner) Sign(ctx context.Context, payload output.InstallStatePayload) (string, error) {
	return m.SignFn(ctx, payload)
}
func (m *MockInstallStateSigner) Verify(ctx context.Context, token string) (*output.InstallStatePayload, error) {
	return m.VerifyFn(ctx, token)
}

// ---------------------------------------------------------------------------
// OAuthStateSigner (plan 07)
// ---------------------------------------------------------------------------

type MockOAuthStateSigner struct {
	SignFn   func(ctx context.Context, payload output.OAuthStatePayload) (string, error)
	VerifyFn func(ctx context.Context, token string) (*output.OAuthStatePayload, error)
}

func (m *MockOAuthStateSigner) Sign(ctx context.Context, payload output.OAuthStatePayload) (string, error) {
	return m.SignFn(ctx, payload)
}
func (m *MockOAuthStateSigner) Verify(ctx context.Context, token string) (*output.OAuthStatePayload, error) {
	return m.VerifyFn(ctx, token)
}

// ---------------------------------------------------------------------------
// VCSUserOAuthClient (plan 07)
// ---------------------------------------------------------------------------

type MockVCSUserOAuthClient struct {
	AuthorizeURLFn                 func(state string) string
	ExchangeCodeFn                 func(ctx context.Context, code string) (*output.OAuthTokenResult, error)
	ListUserInstallationsFn        func(ctx context.Context, accessToken string) ([]vcs.Installation, error)
	ListInstallationRepositoriesFn func(ctx context.Context, accessToken, externalInstallationID string) ([]vcs.InstallationRepo, error)
}

func (m *MockVCSUserOAuthClient) AuthorizeURL(state string) string {
	if m.AuthorizeURLFn != nil {
		return m.AuthorizeURLFn(state)
	}
	return "https://example.test/authorize?state=" + state
}
func (m *MockVCSUserOAuthClient) ExchangeCode(ctx context.Context, code string) (*output.OAuthTokenResult, error) {
	return m.ExchangeCodeFn(ctx, code)
}
func (m *MockVCSUserOAuthClient) ListUserInstallations(ctx context.Context, accessToken string) ([]vcs.Installation, error) {
	return m.ListUserInstallationsFn(ctx, accessToken)
}
func (m *MockVCSUserOAuthClient) ListInstallationRepositories(ctx context.Context, accessToken, externalInstallationID string) ([]vcs.InstallationRepo, error) {
	return m.ListInstallationRepositoriesFn(ctx, accessToken, externalInstallationID)
}

// ---------------------------------------------------------------------------
// VCSUserIdentityRepository (plan 07)
// ---------------------------------------------------------------------------

type MockVCSUserIdentityRepository struct {
	UpsertFn       func(ctx context.Context, ident vcs.UserIdentity) (string, error)
	GetByAccountFn func(ctx context.Context, accountID string, provider vcs.ProviderKind) (*vcs.UserIdentity, error)
	DeleteFn       func(ctx context.Context, id string) error
}

func (m *MockVCSUserIdentityRepository) Upsert(ctx context.Context, ident vcs.UserIdentity) (string, error) {
	return m.UpsertFn(ctx, ident)
}
func (m *MockVCSUserIdentityRepository) GetByAccount(ctx context.Context, accountID string, provider vcs.ProviderKind) (*vcs.UserIdentity, error) {
	return m.GetByAccountFn(ctx, accountID, provider)
}
func (m *MockVCSUserIdentityRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteFn == nil {
		return nil
	}
	return m.DeleteFn(ctx, id)
}

// ---------------------------------------------------------------------------
// VCSRepositoryLinkRepository (plan 07)
// ---------------------------------------------------------------------------

type MockVCSRepositoryLinkRepository struct {
	CreateFn         func(ctx context.Context, link vcs.RepositoryLink) (string, error)
	ListByProjectFn  func(ctx context.Context, organizationID, projectID string) ([]vcs.RepositoryLink, error)
	RemoveFn         func(ctx context.Context, organizationID, id string) error
	ExistsByRepoIDFn func(ctx context.Context, projectID, installationID string, repoID int64) (bool, error)
}

func (m *MockVCSRepositoryLinkRepository) Create(ctx context.Context, link vcs.RepositoryLink) (string, error) {
	return m.CreateFn(ctx, link)
}
func (m *MockVCSRepositoryLinkRepository) ListByProject(ctx context.Context, organizationID, projectID string) ([]vcs.RepositoryLink, error) {
	return m.ListByProjectFn(ctx, organizationID, projectID)
}
func (m *MockVCSRepositoryLinkRepository) Remove(ctx context.Context, organizationID, id string) error {
	return m.RemoveFn(ctx, organizationID, id)
}
func (m *MockVCSRepositoryLinkRepository) ExistsByRepoID(ctx context.Context, projectID, installationID string, repoID int64) (bool, error) {
	return m.ExistsByRepoIDFn(ctx, projectID, installationID, repoID)
}

// ---------------------------------------------------------------------------
// VCSProvider
// ---------------------------------------------------------------------------

// MockVCSProvider implements output.VCSProvider. Only the Fn fields tests
// actually set are exercised — leave the rest nil and calling them will nil-
// panic, which is intentional: it surfaces unexpected interactions quickly.
type MockVCSProvider struct {
	InstallationCloneURLFn func(ctx context.Context, owner, repo string) (string, error)

	GetDefaultBranchFn     func(ctx context.Context, owner, repo string) (string, error)
	CreateBranchFn         func(ctx context.Context, owner, repo, branchName, fromSHA string) error
	DeleteBranchFn         func(ctx context.Context, owner, repo, branchName string) error
	GetLatestCommitFn      func(ctx context.Context, owner, repo, branch string) (*vcs.Commit, error)
	CreatePRFn             func(ctx context.Context, owner, repo string, input vcs.CreatePRInput) (*vcs.PullRequest, error)
	UpdatePRFn             func(ctx context.Context, owner, repo string, prNumber int, input vcs.UpdatePRInput) error
	MergePRFn              func(ctx context.Context, owner, repo string, prNumber int, method vcs.MergeMethod) error
	ClosePRFn              func(ctx context.Context, owner, repo string, prNumber int) error
	ListPRFilesFn          func(ctx context.Context, owner, repo string, prNumber int) ([]vcs.PRFile, error)
	CreateReviewFn         func(ctx context.Context, owner, repo string, prNumber int, input vcs.CreateReviewInput) error
	ListReviewsFn          func(ctx context.Context, owner, repo string, prNumber int) ([]vcs.Review, error)
	ReplyToReviewCommentFn func(ctx context.Context, owner, repo string, prNumber int, commentID int64, body string) error

	GetIssueFn           func(ctx context.Context, owner, repo string, number int) (*vcs.Issue, error)
	ListIssueCommentsFn  func(ctx context.Context, owner, repo string, number int) ([]vcs.IssueComment, error)
	CreateIssueCommentFn func(ctx context.Context, owner, repo string, number int, body string) (*vcs.IssueComment, error)
}

func (m *MockVCSProvider) InstallationCloneURL(ctx context.Context, owner, repo string) (string, error) {
	return m.InstallationCloneURLFn(ctx, owner, repo)
}
func (m *MockVCSProvider) GetDefaultBranch(ctx context.Context, owner, repo string) (string, error) {
	return m.GetDefaultBranchFn(ctx, owner, repo)
}
func (m *MockVCSProvider) CreateBranch(ctx context.Context, owner, repo, branchName, fromSHA string) error {
	return m.CreateBranchFn(ctx, owner, repo, branchName, fromSHA)
}
func (m *MockVCSProvider) DeleteBranch(ctx context.Context, owner, repo, branchName string) error {
	return m.DeleteBranchFn(ctx, owner, repo, branchName)
}
func (m *MockVCSProvider) GetLatestCommit(ctx context.Context, owner, repo, branch string) (*vcs.Commit, error) {
	return m.GetLatestCommitFn(ctx, owner, repo, branch)
}
func (m *MockVCSProvider) CreatePR(ctx context.Context, owner, repo string, input vcs.CreatePRInput) (*vcs.PullRequest, error) {
	return m.CreatePRFn(ctx, owner, repo, input)
}
func (m *MockVCSProvider) UpdatePR(ctx context.Context, owner, repo string, prNumber int, input vcs.UpdatePRInput) error {
	return m.UpdatePRFn(ctx, owner, repo, prNumber, input)
}
func (m *MockVCSProvider) MergePR(ctx context.Context, owner, repo string, prNumber int, method vcs.MergeMethod) error {
	return m.MergePRFn(ctx, owner, repo, prNumber, method)
}
func (m *MockVCSProvider) ClosePR(ctx context.Context, owner, repo string, prNumber int) error {
	return m.ClosePRFn(ctx, owner, repo, prNumber)
}
func (m *MockVCSProvider) ListPRFiles(ctx context.Context, owner, repo string, prNumber int) ([]vcs.PRFile, error) {
	return m.ListPRFilesFn(ctx, owner, repo, prNumber)
}
func (m *MockVCSProvider) CreateReview(ctx context.Context, owner, repo string, prNumber int, input vcs.CreateReviewInput) error {
	return m.CreateReviewFn(ctx, owner, repo, prNumber, input)
}
func (m *MockVCSProvider) ListReviews(ctx context.Context, owner, repo string, prNumber int) ([]vcs.Review, error) {
	return m.ListReviewsFn(ctx, owner, repo, prNumber)
}
func (m *MockVCSProvider) ReplyToReviewComment(ctx context.Context, owner, repo string, prNumber int, commentID int64, body string) error {
	return m.ReplyToReviewCommentFn(ctx, owner, repo, prNumber, commentID, body)
}
func (m *MockVCSProvider) GetIssue(ctx context.Context, owner, repo string, number int) (*vcs.Issue, error) {
	return m.GetIssueFn(ctx, owner, repo, number)
}
func (m *MockVCSProvider) ListIssueComments(ctx context.Context, owner, repo string, number int) ([]vcs.IssueComment, error) {
	return m.ListIssueCommentsFn(ctx, owner, repo, number)
}
func (m *MockVCSProvider) CreateIssueComment(ctx context.Context, owner, repo string, number int, body string) (*vcs.IssueComment, error) {
	return m.CreateIssueCommentFn(ctx, owner, repo, number, body)
}

// ---------------------------------------------------------------------------
// VCSProviderRegistry
// ---------------------------------------------------------------------------

type MockVCSProviderRegistry struct {
	ForInstallationFn func(ctx context.Context, installationID string) (output.VCSProvider, error)
}

func (m *MockVCSProviderRegistry) ForInstallation(ctx context.Context, installationID string) (output.VCSProvider, error) {
	return m.ForInstallationFn(ctx, installationID)
}

// ---------------------------------------------------------------------------
// GitWorkspace
// ---------------------------------------------------------------------------

type MockGitWorkspace struct {
	CloneFn        func(ctx context.Context, cloneURL, branch, destPath string) error
	CheckoutFn     func(ctx context.Context, repoPath, newBranch string) error
	StageAllFn     func(ctx context.Context, repoPath string) error
	CommitFn       func(ctx context.Context, repoPath, message string) (string, error)
	PushFn         func(ctx context.Context, repoPath, branch string) error
	SetRemoteURLFn func(ctx context.Context, repoPath, newURL string) error
	HasChangesFn   func(ctx context.Context, repoPath string) (bool, error)

	// Calls records each method name in the order it was invoked, so tests
	// can assert on sequencing without wiring extra spies.
	Calls []string
}

func (m *MockGitWorkspace) record(op string) { m.Calls = append(m.Calls, op) }

func (m *MockGitWorkspace) Clone(ctx context.Context, cloneURL, branch, destPath string) error {
	m.record("clone")
	return m.CloneFn(ctx, cloneURL, branch, destPath)
}
func (m *MockGitWorkspace) Checkout(ctx context.Context, repoPath, newBranch string) error {
	m.record("checkout")
	return m.CheckoutFn(ctx, repoPath, newBranch)
}
func (m *MockGitWorkspace) StageAll(ctx context.Context, repoPath string) error {
	m.record("stage")
	return m.StageAllFn(ctx, repoPath)
}
func (m *MockGitWorkspace) Commit(ctx context.Context, repoPath, message string) (string, error) {
	m.record("commit")
	return m.CommitFn(ctx, repoPath, message)
}
func (m *MockGitWorkspace) Push(ctx context.Context, repoPath, branch string) error {
	m.record("push")
	return m.PushFn(ctx, repoPath, branch)
}
func (m *MockGitWorkspace) SetRemoteURL(ctx context.Context, repoPath, newURL string) error {
	m.record("set-remote-url")
	return m.SetRemoteURLFn(ctx, repoPath, newURL)
}
func (m *MockGitWorkspace) HasChanges(ctx context.Context, repoPath string) (bool, error) {
	m.record("has-changes")
	return m.HasChangesFn(ctx, repoPath)
}
