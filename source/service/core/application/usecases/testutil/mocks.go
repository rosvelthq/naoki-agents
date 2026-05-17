package testutil

import (
	"context"
	"errors"
	"io"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/template"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// ErrTest is a sentinel used to simulate repository failures in tests.
var ErrTest = errors.New("test error")

// AuthProvider

type MockAuthProvider struct {
	SignupFn         func(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	LoginFn          func(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	RefreshTokenFn   func(ctx context.Context, refreshToken string) (*auth.Session, error)
	LogoutFn         func(ctx context.Context, accessToken string) error
	ValidateTokenFn  func(ctx context.Context, token string) (*auth.Account, error)
	SendEmailOTPFn   func(ctx context.Context, email string) error
	VerifyEmailOTPFn func(ctx context.Context, email, code string) (*auth.Session, error)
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
func (m *MockAuthProvider) SendEmailOTP(ctx context.Context, email string) error {
	return m.SendEmailOTPFn(ctx, email)
}
func (m *MockAuthProvider) VerifyEmailOTP(ctx context.Context, email, code string) (*auth.Session, error) {
	return m.VerifyEmailOTPFn(ctx, email, code)
}

// TxManager / Tx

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

// AccountRepository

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

// OrganizationRepository

type MockOrganizationRepository struct {
	CreateFn          func(ctx context.Context, org organization.Organization) (string, error)
	GetByIDFn         func(ctx context.Context, id string) (*organization.Organization, error)
	UpdateFn          func(ctx context.Context, org organization.Organization) error
	DeleteFn          func(ctx context.Context, id string) error
	HasActiveProjectsFn func(ctx context.Context, id string) (bool, error)
	AddMemberFn       func(ctx context.Context, accountID, organizationID string) error
	IsMemberFn        func(ctx context.Context, accountID, organizationID string) (bool, error)
	ListMembersFn     func(ctx context.Context, organizationID string) ([]organization.Member, error)
	GetMemberFn       func(ctx context.Context, organizationID, accountID string) (*organization.Member, error)
	UpdateMemberFn    func(ctx context.Context, member organization.Member) error
	RemoveMemberFn    func(ctx context.Context, organizationID, accountID string) error
	CountOwnersFn     func(ctx context.Context, organizationID string) (int, error)
	ListByAccountFn   func(ctx context.Context, accountID string) ([]organization.OrganizationWithMembership, error)
}

func (m *MockOrganizationRepository) Create(ctx context.Context, org organization.Organization) (string, error) {
	return m.CreateFn(ctx, org)
}
func (m *MockOrganizationRepository) GetByID(ctx context.Context, id string) (*organization.Organization, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *MockOrganizationRepository) Update(ctx context.Context, org organization.Organization) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, org)
	}
	return nil
}
func (m *MockOrganizationRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, id)
	}
	return nil
}
func (m *MockOrganizationRepository) HasActiveProjects(ctx context.Context, id string) (bool, error) {
	if m.HasActiveProjectsFn != nil {
		return m.HasActiveProjectsFn(ctx, id)
	}
	return false, nil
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
func (m *MockOrganizationRepository) ListMembers(ctx context.Context, organizationID string) ([]organization.Member, error) {
	if m.ListMembersFn != nil {
		return m.ListMembersFn(ctx, organizationID)
	}
	return nil, nil
}
func (m *MockOrganizationRepository) GetMember(ctx context.Context, organizationID, accountID string) (*organization.Member, error) {
	if m.GetMemberFn != nil {
		return m.GetMemberFn(ctx, organizationID, accountID)
	}
	return nil, nil
}
func (m *MockOrganizationRepository) UpdateMember(ctx context.Context, member organization.Member) error {
	if m.UpdateMemberFn != nil {
		return m.UpdateMemberFn(ctx, member)
	}
	return nil
}
func (m *MockOrganizationRepository) RemoveMember(ctx context.Context, organizationID, accountID string) error {
	if m.RemoveMemberFn != nil {
		return m.RemoveMemberFn(ctx, organizationID, accountID)
	}
	return nil
}
func (m *MockOrganizationRepository) CountOwners(ctx context.Context, organizationID string) (int, error) {
	if m.CountOwnersFn != nil {
		return m.CountOwnersFn(ctx, organizationID)
	}
	return 1, nil
}
func (m *MockOrganizationRepository) ListByAccount(ctx context.Context, accountID string) ([]organization.OrganizationWithMembership, error) {
	if m.ListByAccountFn != nil {
		return m.ListByAccountFn(ctx, accountID)
	}
	return nil, nil
}

// ProjectRepository

type MockProjectRepository struct {
	CreateFn               func(ctx context.Context, p project.Project) (string, error)
	GetByIDFn              func(ctx context.Context, organizationID, projectID string) (*project.Project, error)
	GetOrgIDByProjectIDFn  func(ctx context.Context, projectID string) (string, error)
	ListFn                 func(ctx context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error)
	DeleteFn               func(ctx context.Context, organizationID, projectID string) error
	UpsertDirectivesFn     func(ctx context.Context, directives []project.Directive) error
	ListDirectivesFn       func(ctx context.Context, projectID string, kind *project.DirectiveKind, offset, limit int) ([]project.Directive, int, error)
	RemoveDirectiveFn      func(ctx context.Context, projectID, directiveID string) error
}

func (m *MockProjectRepository) Create(ctx context.Context, p project.Project) (string, error) {
	return m.CreateFn(ctx, p)
}
func (m *MockProjectRepository) GetByID(ctx context.Context, organizationID, projectID string) (*project.Project, error) {
	return m.GetByIDFn(ctx, organizationID, projectID)
}
func (m *MockProjectRepository) GetOrgIDByProjectID(ctx context.Context, projectID string) (string, error) {
	if m.GetOrgIDByProjectIDFn != nil {
		return m.GetOrgIDByProjectIDFn(ctx, projectID)
	}
	return "", nil
}
func (m *MockProjectRepository) List(ctx context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error) {
	return m.ListFn(ctx, organizationID, offset, limit)
}
func (m *MockProjectRepository) Delete(ctx context.Context, organizationID, projectID string) error {
	return m.DeleteFn(ctx, organizationID, projectID)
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

// TicketTrackerRepository

type MockTicketTrackerRepository struct {
	CreateFn        func(ctx context.Context, t tickettracker.TicketTracker) (string, error)
	GetByIDFn       func(ctx context.Context, id string) (*tickettracker.TicketTracker, error)
	ListByProjectFn func(ctx context.Context, projectID string, offset, limit int) ([]tickettracker.TicketTracker, int, error)
	DeleteFn        func(ctx context.Context, id string) error
}

func (m *MockTicketTrackerRepository) Create(ctx context.Context, t tickettracker.TicketTracker) (string, error) {
	return m.CreateFn(ctx, t)
}
func (m *MockTicketTrackerRepository) GetByID(ctx context.Context, id string) (*tickettracker.TicketTracker, error) {
	return m.GetByIDFn(ctx, id)
}
func (m *MockTicketTrackerRepository) ListByProject(ctx context.Context, projectID string, offset, limit int) ([]tickettracker.TicketTracker, int, error) {
	return m.ListByProjectFn(ctx, projectID, offset, limit)
}
func (m *MockTicketTrackerRepository) Delete(ctx context.Context, id string) error {
	return m.DeleteFn(ctx, id)
}

// TicketRepository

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
	LinkChildrenFn   func(ctx context.Context, parentID string, childIDs []string) error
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
func (m *MockTicketRepository) LinkChildren(ctx context.Context, parentID string, childIDs []string) error {
	return m.LinkChildrenFn(ctx, parentID, childIDs)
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

// VCSInstallationRepository

type MockVCSInstallationRepository struct {
	UpsertFn               func(ctx context.Context, inst vcs.Installation) (string, error)
	GetByIDFn              func(ctx context.Context, id string) (*vcs.Installation, error)
	GetByInstallationRIDFn func(ctx context.Context, provider vcs.ProviderKind, installationRID string) (*vcs.Installation, error)
	RemoveFn               func(ctx context.Context, id string) error
}

func (m *MockVCSInstallationRepository) Upsert(ctx context.Context, inst vcs.Installation) (string, error) {
	return m.UpsertFn(ctx, inst)
}
func (m *MockVCSInstallationRepository) GetByID(ctx context.Context, id string) (*vcs.Installation, error) {
	return m.GetByIDFn(ctx, id)
}
func (m *MockVCSInstallationRepository) GetByInstallationRID(ctx context.Context, provider vcs.ProviderKind, installationRID string) (*vcs.Installation, error) {
	return m.GetByInstallationRIDFn(ctx, provider, installationRID)
}
func (m *MockVCSInstallationRepository) Remove(ctx context.Context, id string) error {
	return m.RemoveFn(ctx, id)
}

// VCSAppClient

type MockVCSAppClient struct {
	GetInstallationFn func(ctx context.Context, externalID string) (*vcs.Installation, error)
}

func (m *MockVCSAppClient) GetInstallation(ctx context.Context, externalID string) (*vcs.Installation, error) {
	return m.GetInstallationFn(ctx, externalID)
}

// InstallStateSigner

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

// OAuthStateSigner (plan 07)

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

// VCSUserOAuthClient (plan 07)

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

// VCSUserIdentityRepository (plan 07)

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

// VCSRepositoryLinkRepository (plan 07)

type MockVCSRepositoryLinkRepository struct {
	CreateFn                       func(ctx context.Context, link vcs.RepositoryLink) (string, error)
	ListByProjectFn                func(ctx context.Context, projectID string) ([]vcs.RepositoryLink, error)
	ListByProjectWithRepoFn        func(ctx context.Context, projectID string) ([]vcs.RepositoryLinkWithRepo, error)
	RemoveFn                       func(ctx context.Context, id string) error
	ExistsByProjectAndRepositoryFn func(ctx context.Context, projectID, repositoryID string) (bool, error)
	GetProjectIDByRepositoryIDFn   func(ctx context.Context, repositoryID string) (string, error)
}

func (m *MockVCSRepositoryLinkRepository) Create(ctx context.Context, link vcs.RepositoryLink) (string, error) {
	return m.CreateFn(ctx, link)
}
func (m *MockVCSRepositoryLinkRepository) ListByProject(ctx context.Context, projectID string) ([]vcs.RepositoryLink, error) {
	return m.ListByProjectFn(ctx, projectID)
}
func (m *MockVCSRepositoryLinkRepository) ListByProjectWithRepo(ctx context.Context, projectID string) ([]vcs.RepositoryLinkWithRepo, error) {
	return m.ListByProjectWithRepoFn(ctx, projectID)
}
func (m *MockVCSRepositoryLinkRepository) Remove(ctx context.Context, id string) error {
	return m.RemoveFn(ctx, id)
}
func (m *MockVCSRepositoryLinkRepository) ExistsByProjectAndRepository(ctx context.Context, projectID, repositoryID string) (bool, error) {
	return m.ExistsByProjectAndRepositoryFn(ctx, projectID, repositoryID)
}
func (m *MockVCSRepositoryLinkRepository) GetProjectIDByRepositoryID(ctx context.Context, repositoryID string) (string, error) {
	if m.GetProjectIDByRepositoryIDFn == nil {
		return "", nil
	}
	return m.GetProjectIDByRepositoryIDFn(ctx, repositoryID)
}

// VCSRepositoryRepository

type MockVCSRepositoryRepository struct {
	GetByIDFn                 func(ctx context.Context, id string) (*vcs.Repository, error)
	GetByInstallationAndRIDFn func(ctx context.Context, installationID string, repositoryRID int64) (*vcs.Repository, error)
	UpsertFn                  func(ctx context.Context, r vcs.Repository) (*vcs.Repository, error)
	ListByInstallationFn      func(ctx context.Context, installationID string) ([]vcs.Repository, error)
}

func (m *MockVCSRepositoryRepository) GetByID(ctx context.Context, id string) (*vcs.Repository, error) {
	return m.GetByIDFn(ctx, id)
}
func (m *MockVCSRepositoryRepository) GetByInstallationAndRID(ctx context.Context, installationID string, repositoryRID int64) (*vcs.Repository, error) {
	return m.GetByInstallationAndRIDFn(ctx, installationID, repositoryRID)
}
func (m *MockVCSRepositoryRepository) Upsert(ctx context.Context, r vcs.Repository) (*vcs.Repository, error) {
	return m.UpsertFn(ctx, r)
}
func (m *MockVCSRepositoryRepository) ListByInstallation(ctx context.Context, installationID string) ([]vcs.Repository, error) {
	return m.ListByInstallationFn(ctx, installationID)
}

// VCSProvider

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

	CreateRepositoryFn func(ctx context.Context, owner string, input vcs.CreateRepoInput) (*vcs.CreatedRepo, error)

	ListTreeFn       func(ctx context.Context, owner, repo, ref, path string, recursive bool) ([]vcs.TreeEntry, error)
	GetFileContentFn func(ctx context.Context, owner, repo, ref, path string) ([]byte, error)
	TarballAtFn      func(ctx context.Context, owner, repo, ref string) (io.ReadCloser, error)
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
func (m *MockVCSProvider) CreateRepository(ctx context.Context, owner string, input vcs.CreateRepoInput) (*vcs.CreatedRepo, error) {
	return m.CreateRepositoryFn(ctx, owner, input)
}
func (m *MockVCSProvider) ListTree(ctx context.Context, owner, repo, ref, path string, recursive bool) ([]vcs.TreeEntry, error) {
	return m.ListTreeFn(ctx, owner, repo, ref, path, recursive)
}
func (m *MockVCSProvider) GetFileContent(ctx context.Context, owner, repo, ref, path string) ([]byte, error) {
	return m.GetFileContentFn(ctx, owner, repo, ref, path)
}
func (m *MockVCSProvider) TarballAt(ctx context.Context, owner, repo, ref string) (io.ReadCloser, error) {
	if m.TarballAtFn == nil {
		return nil, nil
	}
	return m.TarballAtFn(ctx, owner, repo, ref)
}

// VCSProviderRegistry

type MockVCSProviderRegistry struct {
	ForInstallationFn func(ctx context.Context, installationID string) (output.VCSProvider, error)
}

func (m *MockVCSProviderRegistry) ForInstallation(ctx context.Context, installationID string) (output.VCSProvider, error) {
	return m.ForInstallationFn(ctx, installationID)
}

// GitWorkspace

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

// OrgRoleRepository

type MockOrgRoleRepository struct {
	ListRolesFn     func(ctx context.Context) ([]organization.Role, error)
	GetRoleByNameFn func(ctx context.Context, name string) (*organization.Role, error)
	GetPermissionsFn func(ctx context.Context, roleID string) ([]organization.Permission, error)
}

func (m *MockOrgRoleRepository) ListRoles(ctx context.Context) ([]organization.Role, error) {
	if m.ListRolesFn != nil {
		return m.ListRolesFn(ctx)
	}
	return nil, nil
}
func (m *MockOrgRoleRepository) GetRoleByName(ctx context.Context, name string) (*organization.Role, error) {
	if m.GetRoleByNameFn != nil {
		return m.GetRoleByNameFn(ctx, name)
	}
	return nil, nil
}
func (m *MockOrgRoleRepository) GetPermissions(ctx context.Context, roleID string) ([]organization.Permission, error) {
	if m.GetPermissionsFn != nil {
		return m.GetPermissionsFn(ctx, roleID)
	}
	return nil, nil
}

// ProjectMemberRepository

type MockProjectMemberRepository struct {
	AddFn                  func(ctx context.Context, member project.Member) error
	RemoveFn               func(ctx context.Context, projectID, accountID string) error
	RemoveByOrganizationFn func(ctx context.Context, organizationID, accountID string) error
	ListFn                 func(ctx context.Context, projectID string) ([]project.Member, error)
	UpdateFn               func(ctx context.Context, member project.Member) error
	GetFn                  func(ctx context.Context, projectID, accountID string) (*project.Member, error)
}

func (m *MockProjectMemberRepository) Add(ctx context.Context, member project.Member) error {
	if m.AddFn != nil {
		return m.AddFn(ctx, member)
	}
	return nil
}
func (m *MockProjectMemberRepository) Remove(ctx context.Context, projectID, accountID string) error {
	if m.RemoveFn != nil {
		return m.RemoveFn(ctx, projectID, accountID)
	}
	return nil
}
func (m *MockProjectMemberRepository) RemoveByOrganization(ctx context.Context, organizationID, accountID string) error {
	if m.RemoveByOrganizationFn != nil {
		return m.RemoveByOrganizationFn(ctx, organizationID, accountID)
	}
	return nil
}
func (m *MockProjectMemberRepository) List(ctx context.Context, projectID string) ([]project.Member, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx, projectID)
	}
	return nil, nil
}
func (m *MockProjectMemberRepository) Update(ctx context.Context, member project.Member) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, member)
	}
	return nil
}
func (m *MockProjectMemberRepository) Get(ctx context.Context, projectID, accountID string) (*project.Member, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, projectID, accountID)
	}
	return nil, nil
}

// ProjectRoleRepository

type MockProjectRoleRepository struct {
	ListRolesFn     func(ctx context.Context) ([]project.Role, error)
	GetRoleByNameFn func(ctx context.Context, name string) (*project.Role, error)
	GetPermissionsFn func(ctx context.Context, roleID string) ([]project.Permission, error)
}

func (m *MockProjectRoleRepository) ListRoles(ctx context.Context) ([]project.Role, error) {
	if m.ListRolesFn != nil {
		return m.ListRolesFn(ctx)
	}
	return nil, nil
}
func (m *MockProjectRoleRepository) GetRoleByName(ctx context.Context, name string) (*project.Role, error) {
	if m.GetRoleByNameFn != nil {
		return m.GetRoleByNameFn(ctx, name)
	}
	return nil, nil
}
func (m *MockProjectRoleRepository) GetPermissions(ctx context.Context, roleID string) ([]project.Permission, error) {
	if m.GetPermissionsFn != nil {
		return m.GetPermissionsFn(ctx, roleID)
	}
	return nil, nil
}

// InviteTokenRepository

type MockInviteTokenRepository struct {
	CreateFn    func(ctx context.Context, token invite.InviteToken) error
	GetByTokenFn func(ctx context.Context, token string) (*invite.InviteToken, error)
	MarkUsedFn  func(ctx context.Context, token string, acceptedBy string) (bool, error)
}

func (m *MockInviteTokenRepository) Create(ctx context.Context, token invite.InviteToken) error {
	if m.CreateFn != nil {
		return m.CreateFn(ctx, token)
	}
	return nil
}
func (m *MockInviteTokenRepository) GetByToken(ctx context.Context, token string) (*invite.InviteToken, error) {
	if m.GetByTokenFn != nil {
		return m.GetByTokenFn(ctx, token)
	}
	return nil, nil
}
func (m *MockInviteTokenRepository) MarkUsed(ctx context.Context, token string, acceptedBy string) (bool, error) {
	if m.MarkUsedFn != nil {
		return m.MarkUsedFn(ctx, token, acceptedBy)
	}
	return true, nil
}

// PermissionEnforcer

type MockPermissionEnforcer struct {
	CanFn          func(ctx context.Context, accountID, organizationID, resource, action string) error
	CanInProjectFn func(ctx context.Context, accountID, projectID, resource, action string) error
	IsOwnerFn      func(ctx context.Context, accountID, organizationID string) (bool, error)
}

func (m *MockPermissionEnforcer) Can(ctx context.Context, accountID, organizationID, resource, action string) error {
	if m.CanFn != nil {
		return m.CanFn(ctx, accountID, organizationID, resource, action)
	}
	return nil
}
func (m *MockPermissionEnforcer) CanInProject(ctx context.Context, accountID, projectID, resource, action string) error {
	if m.CanInProjectFn != nil {
		return m.CanInProjectFn(ctx, accountID, projectID, resource, action)
	}
	return nil
}
func (m *MockPermissionEnforcer) IsOwner(ctx context.Context, accountID, organizationID string) (bool, error) {
	if m.IsOwnerFn != nil {
		return m.IsOwnerFn(ctx, accountID, organizationID)
	}
	return false, nil
}

// EmailSender

type MockEmailSender struct {
	SendFn func(ctx context.Context, msg output.EmailMessage) error
}

func (m *MockEmailSender) Send(ctx context.Context, msg output.EmailMessage) error {
	if m.SendFn != nil {
		return m.SendFn(ctx, msg)
	}
	return nil
}

// TemplateRepository

type MockTemplateRepository struct {
	CreateFn                 func(ctx context.Context, t template.Template) (string, error)
	GetByIDFn                func(ctx context.Context, id string) (*template.Template, error)
	GetLatestByPackageIDFn   func(ctx context.Context, packageID string) (*template.Template, error)
	GetByPackageIDAndVersionFn func(ctx context.Context, packageID string, version int) (*template.Template, error)
	ListLatestFn             func(ctx context.Context, stacksFilter template.Stacks, offset, limit int) ([]template.Template, int, error)
	ListVersionsFn           func(ctx context.Context, packageID string) ([]template.Template, error)
	DeprecateFn              func(ctx context.Context, packageID string) error
}

func (m *MockTemplateRepository) Create(ctx context.Context, t template.Template) (string, error) {
	if m.CreateFn != nil {
		return m.CreateFn(ctx, t)
	}
	return "", nil
}
func (m *MockTemplateRepository) GetByID(ctx context.Context, id string) (*template.Template, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *MockTemplateRepository) GetLatestByPackageID(ctx context.Context, packageID string) (*template.Template, error) {
	if m.GetLatestByPackageIDFn != nil {
		return m.GetLatestByPackageIDFn(ctx, packageID)
	}
	return nil, nil
}
func (m *MockTemplateRepository) GetByPackageIDAndVersion(ctx context.Context, packageID string, version int) (*template.Template, error) {
	if m.GetByPackageIDAndVersionFn != nil {
		return m.GetByPackageIDAndVersionFn(ctx, packageID, version)
	}
	return nil, nil
}
func (m *MockTemplateRepository) ListLatest(ctx context.Context, stacksFilter template.Stacks, offset, limit int) ([]template.Template, int, error) {
	if m.ListLatestFn != nil {
		return m.ListLatestFn(ctx, stacksFilter, offset, limit)
	}
	return nil, 0, nil
}
func (m *MockTemplateRepository) ListVersions(ctx context.Context, packageID string) ([]template.Template, error) {
	if m.ListVersionsFn != nil {
		return m.ListVersionsFn(ctx, packageID)
	}
	return nil, nil
}
func (m *MockTemplateRepository) Deprecate(ctx context.Context, packageID string) error {
	if m.DeprecateFn != nil {
		return m.DeprecateFn(ctx, packageID)
	}
	return nil
}

var _ output.TemplateRepository = (*MockTemplateRepository)(nil)
