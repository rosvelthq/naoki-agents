package testutil

import (
	"context"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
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
	CreateFn    func(ctx context.Context, org organization.Organization) (string, error)
	AddMemberFn func(ctx context.Context, accountID, organizationID string) error
	IsMemberFn  func(ctx context.Context, accountID, organizationID string) (bool, error)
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
