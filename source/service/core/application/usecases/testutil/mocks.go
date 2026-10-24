package testutil

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/commentpin"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/template"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

// TicketEventGetByIDNoop embed in partial TicketEventRepository test fakes.
type TicketEventGetByIDNoop struct{}

func (TicketEventGetByIDNoop) GetByID(context.Context, string) (*ticketevent.Event, error) {
	return nil, nil
}

func (TicketEventGetByIDNoop) FindExecutedByAttemptID(context.Context, string, string) (*ticketevent.Event, error) {
	return nil, nil
}

func (TicketEventGetByIDNoop) ListByTicket(context.Context, string, int, int) ([]ticketevent.Event, int, error) {
	return nil, 0, nil
}

// ErrTest is a sentinel used to simulate repository failures in tests.
var ErrTest = errors.New("test error")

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

type MockAccountRepository struct {
	CreateFn                func(ctx context.Context, account auth.Account) error
	ExistsFn                func(ctx context.Context, id string) (bool, error)
	GetEmailsByAccountIDsFn func(ctx context.Context, accountIDs []string) (map[string]string, error)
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
func (m *MockAccountRepository) GetEmailsByAccountIDs(ctx context.Context, accountIDs []string) (map[string]string, error) {
	if m.GetEmailsByAccountIDsFn != nil {
		return m.GetEmailsByAccountIDsFn(ctx, accountIDs)
	}
	return map[string]string{}, nil
}

type MockOrganizationRepository struct {
	CreateFn                   func(ctx context.Context, org organization.Organization) (string, error)
	GetByIDFn                  func(ctx context.Context, id string) (*organization.Organization, error)
	UpdateFn                   func(ctx context.Context, org organization.Organization) error
	DeleteFn                   func(ctx context.Context, id string) error
	HasActiveProjectsFn        func(ctx context.Context, id string) (bool, error)
	AddMemberFn                func(ctx context.Context, accountID, organizationID string) error
	IsMemberFn                 func(ctx context.Context, accountID, organizationID string) (bool, error)
	ListMembersFn              func(ctx context.Context, organizationID string) ([]organization.Member, error)
	GetMemberFn                func(ctx context.Context, organizationID, accountID string) (*organization.Member, error)
	UpdateMemberFn             func(ctx context.Context, member organization.Member) error
	RemoveMemberFn             func(ctx context.Context, organizationID, accountID string) error
	CountOwnersFn              func(ctx context.Context, organizationID string) (int, error)
	ListByAccountFn            func(ctx context.Context, accountID string) ([]organization.OrganizationWithMembership, error)
	GetOrganizationIDByTokenFn func(ctx context.Context, token string) (string, error)
	CountActiveMembersFn       func(ctx context.Context, organizationID string) (int64, error)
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
func (m *MockOrganizationRepository) GetOrganizationIDByToken(ctx context.Context, token string) (string, error) {
	if m.GetOrganizationIDByTokenFn != nil {
		return m.GetOrganizationIDByTokenFn(ctx, token)
	}
	return "", nil
}
func (m *MockOrganizationRepository) CountActiveMembers(ctx context.Context, organizationID string) (int64, error) {
	if m.CountActiveMembersFn != nil {
		return m.CountActiveMembersFn(ctx, organizationID)
	}
	return 0, nil
}

type MockProjectRepository struct {
	CreateFn              func(ctx context.Context, p project.Project) (string, error)
	GetByIDFn             func(ctx context.Context, projectID string) (*project.Project, error)
	ListFn                func(ctx context.Context, offset, limit int) ([]project.Summary, int, error)
	UpdateFn              func(ctx context.Context, projectID, name string) error
	DeleteFn              func(ctx context.Context, projectID string) error
	CountByOrganizationFn func(ctx context.Context, organizationID string) (int64, error)
}

func (m *MockProjectRepository) Create(ctx context.Context, p project.Project) (string, error) {
	return m.CreateFn(ctx, p)
}
func (m *MockProjectRepository) GetByID(ctx context.Context, projectID string) (*project.Project, error) {
	return m.GetByIDFn(ctx, projectID)
}
func (m *MockProjectRepository) List(ctx context.Context, offset, limit int) ([]project.Summary, int, error) {
	return m.ListFn(ctx, offset, limit)
}
func (m *MockProjectRepository) Update(ctx context.Context, projectID, name string) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, projectID, name)
	}
	return nil
}
func (m *MockProjectRepository) Delete(ctx context.Context, projectID string) error {
	return m.DeleteFn(ctx, projectID)
}
func (m *MockProjectRepository) CountByOrganization(ctx context.Context, organizationID string) (int64, error) {
	if m.CountByOrganizationFn != nil {
		return m.CountByOrganizationFn(ctx, organizationID)
	}
	return 0, nil
}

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

type MockTicketRepository struct {
	CreateFn                     func(ctx context.Context, t ticket.Ticket) (string, error)
	GetByIDFn                    func(ctx context.Context, id string) (*ticket.Ticket, error)
	UpdateFn                     func(ctx context.Context, t ticket.Ticket) error
	DeleteFn                     func(ctx context.Context, id string) error
	ListByTrackerFn              func(ctx context.Context, ticketTrackerID string, offset, limit int) ([]ticket.Ticket, int, error)
	ListByProjectAndStatusesFn   func(ctx context.Context, projectID string, statuses []ticket.Status) ([]ticket.Ticket, error)
	ListByProjectAndKindFn       func(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error)
	AddLabelFn                   func(ctx context.Context, ticketID, label string) error
	RemoveLabelFn                func(ctx context.Context, ticketID, label string) error
	ListLabelsFn                 func(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Label, int, error)
	AddRelationFn                func(ctx context.Context, r ticket.Relation) (string, error)
	LinkChildrenFn               func(ctx context.Context, parentID string, childIDs []string) error
	GetRelationByIDFn            func(ctx context.Context, id string) (*ticket.Relation, error)
	RemoveRelationFn             func(ctx context.Context, id string) error
	ListRelationsFn              func(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Relation, int, error)
	ListChildrenFn               func(ctx context.Context, parentID string) ([]ticket.Relation, error)
	ListBlockersFn               func(ctx context.Context, ticketID string) ([]ticket.Relation, error)
	ListBlockedByFn              func(ctx context.Context, ticketID string) ([]ticket.Relation, error)
	CreateThreadFn               func(ctx context.Context, t ticket.Thread) (string, error)
	GetThreadByIDFn              func(ctx context.Context, id string) (*ticket.Thread, error)
	ListThreadsFn                func(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error)
	DeleteThreadFn               func(ctx context.Context, id string) error
	UpdateThreadFn               func(ctx context.Context, t ticket.Thread) error
	AddThreadMemberFn            func(ctx context.Context, threadID, accountID string) error
	RemoveThreadMemberFn         func(ctx context.Context, threadID, accountID string) error
	ListThreadMemberAccountIDsFn func(ctx context.Context, threadID string) ([]string, error)
	CreateMessageFn              func(ctx context.Context, m ticket.Message) (string, time.Time, error)
	GetMessageByIDFn             func(ctx context.Context, id string) (*ticket.Message, error)
	ListMessagesFn               func(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error)
	CountByOrganizationFn        func(ctx context.Context, organizationID string) (int64, error)
	CreateCommentPinFn           func(ctx context.Context, p commentpin.Pin) (string, time.Time, error)
	GetCommentPinByIDFn          func(ctx context.Context, id string) (*commentpin.Pin, error)
	ListCommentPinsFn            func(ctx context.Context, ticketID string, offset, limit int) ([]commentpin.Pin, int, error)
	SetCommentPinResolvedFn      func(ctx context.Context, id string, resolved bool) error
	DeleteCommentPinFn           func(ctx context.Context, id string) error
	CreateCommentPinMessageFn    func(ctx context.Context, m commentpin.Message) (string, time.Time, error)
	UpdateMessageContentFn       func(ctx context.Context, messageID, content string) error
	UpdateUserMessageContentFn   func(ctx context.Context, messageID, content string) error
	DeleteUserMessageFn          func(ctx context.Context, messageID string) error
	BumpMessagesCreatedAtFn      func(ctx context.Context, messageIDs []string, at time.Time) error
	PublishMessagesFn            func(ctx context.Context, messageIDs []string, at time.Time) error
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
	if m.DeleteFn == nil {
		return nil
	}
	return m.DeleteFn(ctx, id)
}
func (m *MockTicketRepository) ListByTracker(ctx context.Context, ticketTrackerID string, offset, limit int) ([]ticket.Ticket, int, error) {
	return m.ListByTrackerFn(ctx, ticketTrackerID, offset, limit)
}
func (m *MockTicketRepository) ListByProjectAndStatuses(ctx context.Context, projectID string, statuses []ticket.Status) ([]ticket.Ticket, error) {
	if m.ListByProjectAndStatusesFn == nil {
		return nil, nil
	}
	return m.ListByProjectAndStatusesFn(ctx, projectID, statuses)
}
func (m *MockTicketRepository) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	if m.ListByProjectAndKindFn == nil {
		return nil, 0, nil
	}
	return m.ListByProjectAndKindFn(ctx, projectID, kind, offset, limit)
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
func (m *MockTicketRepository) GetRelationByID(ctx context.Context, id string) (*ticket.Relation, error) {
	if m.GetRelationByIDFn == nil {
		return nil, nil
	}
	return m.GetRelationByIDFn(ctx, id)
}
func (m *MockTicketRepository) RemoveRelation(ctx context.Context, id string) error {
	return m.RemoveRelationFn(ctx, id)
}
func (m *MockTicketRepository) ListRelations(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Relation, int, error) {
	if m.ListRelationsFn == nil {
		return nil, 0, nil
	}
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
	if m.CreateThreadFn == nil {
		return "thread-" + string(t.Type), nil
	}
	return m.CreateThreadFn(ctx, t)
}
func (m *MockTicketRepository) GetThreadByID(ctx context.Context, id string) (*ticket.Thread, error) {
	if m.GetThreadByIDFn == nil {
		return nil, nil
	}
	return m.GetThreadByIDFn(ctx, id)
}
func (m *MockTicketRepository) DeleteThread(ctx context.Context, id string) error {
	if m.DeleteThreadFn == nil {
		return nil
	}
	return m.DeleteThreadFn(ctx, id)
}
func (m *MockTicketRepository) UpdateThread(ctx context.Context, t ticket.Thread) error {
	if m.UpdateThreadFn == nil {
		return nil
	}
	return m.UpdateThreadFn(ctx, t)
}
func (m *MockTicketRepository) AddThreadMember(ctx context.Context, threadID, accountID string) error {
	if m.AddThreadMemberFn == nil {
		return nil
	}
	return m.AddThreadMemberFn(ctx, threadID, accountID)
}
func (m *MockTicketRepository) RemoveThreadMember(ctx context.Context, threadID, accountID string) error {
	if m.RemoveThreadMemberFn == nil {
		return nil
	}
	return m.RemoveThreadMemberFn(ctx, threadID, accountID)
}
func (m *MockTicketRepository) ListThreadMemberAccountIDs(ctx context.Context, threadID string) ([]string, error) {
	if m.ListThreadMemberAccountIDsFn == nil {
		return nil, nil
	}
	return m.ListThreadMemberAccountIDsFn(ctx, threadID)
}
func (m *MockTicketRepository) ListThreads(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error) {
	if m.ListThreadsFn == nil {
		return nil, 0, nil
	}
	return m.ListThreadsFn(ctx, ticketID, offset, limit)
}
func (m *MockTicketRepository) CreateMessage(ctx context.Context, msg ticket.Message) (string, time.Time, error) {
	return m.CreateMessageFn(ctx, msg)
}
func (m *MockTicketRepository) GetMessageByID(ctx context.Context, id string) (*ticket.Message, error) {
	if m.GetMessageByIDFn == nil {
		return nil, nil
	}
	return m.GetMessageByIDFn(ctx, id)
}
func (m *MockTicketRepository) ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
	return m.ListMessagesFn(ctx, threadID, offset, limit)
}
func (m *MockTicketRepository) CountByOrganization(ctx context.Context, organizationID string) (int64, error) {
	if m.CountByOrganizationFn != nil {
		return m.CountByOrganizationFn(ctx, organizationID)
	}
	return 0, nil
}
func (m *MockTicketRepository) CreateCommentPin(ctx context.Context, p commentpin.Pin) (string, time.Time, error) {
	if m.CreateCommentPinFn == nil {
		return "pin-1", time.Time{}, nil
	}
	return m.CreateCommentPinFn(ctx, p)
}
func (m *MockTicketRepository) GetCommentPinByID(ctx context.Context, id string) (*commentpin.Pin, error) {
	if m.GetCommentPinByIDFn == nil {
		return nil, nil
	}
	return m.GetCommentPinByIDFn(ctx, id)
}
func (m *MockTicketRepository) ListCommentPins(ctx context.Context, ticketID string, offset, limit int) ([]commentpin.Pin, int, error) {
	if m.ListCommentPinsFn == nil {
		return nil, 0, nil
	}
	return m.ListCommentPinsFn(ctx, ticketID, offset, limit)
}
func (m *MockTicketRepository) SetCommentPinResolved(ctx context.Context, id string, resolved bool) error {
	if m.SetCommentPinResolvedFn == nil {
		return nil
	}
	return m.SetCommentPinResolvedFn(ctx, id, resolved)
}
func (m *MockTicketRepository) DeleteCommentPin(ctx context.Context, id string) error {
	if m.DeleteCommentPinFn == nil {
		return nil
	}
	return m.DeleteCommentPinFn(ctx, id)
}
func (m *MockTicketRepository) CreateCommentPinMessage(ctx context.Context, msg commentpin.Message) (string, time.Time, error) {
	if m.CreateCommentPinMessageFn == nil {
		return "msg-1", time.Time{}, nil
	}
	return m.CreateCommentPinMessageFn(ctx, msg)
}
func (m *MockTicketRepository) UpdateMessageContent(ctx context.Context, messageID, content string) error {
	if m.UpdateMessageContentFn == nil {
		return nil
	}
	return m.UpdateMessageContentFn(ctx, messageID, content)
}

func (m *MockTicketRepository) UpdateUserMessageContent(ctx context.Context, messageID, content string) error {
	if m.UpdateUserMessageContentFn == nil {
		return nil
	}
	return m.UpdateUserMessageContentFn(ctx, messageID, content)
}

func (m *MockTicketRepository) DeleteUserMessage(ctx context.Context, messageID string) error {
	if m.DeleteUserMessageFn == nil {
		return nil
	}
	return m.DeleteUserMessageFn(ctx, messageID)
}

func (m *MockTicketRepository) BumpMessagesCreatedAt(ctx context.Context, messageIDs []string, at time.Time) error {
	if m.BumpMessagesCreatedAtFn == nil {
		return nil
	}
	return m.BumpMessagesCreatedAtFn(ctx, messageIDs, at)
}

func (m *MockTicketRepository) PublishMessages(ctx context.Context, messageIDs []string, at time.Time) error {
	if m.PublishMessagesFn != nil {
		return m.PublishMessagesFn(ctx, messageIDs, at)
	}
	// Compat for older tests that only stubbed BumpMessagesCreatedAt.
	if m.BumpMessagesCreatedAtFn != nil {
		return m.BumpMessagesCreatedAtFn(ctx, messageIDs, at)
	}
	return nil
}

type MockSessionStateRepository struct {
	EnsureFn                         func(ctx context.Context, ticketID, chatThreadID string) error
	GetByTicketIDFn                  func(ctx context.Context, ticketID string) (*ticket.SessionState, error)
	AcquireSendLeaseFn               func(ctx context.Context, ticketID, accountID, leaseID string, timeout time.Duration) (ticket.SessionLeaseAcquireResult, error)
	ReleaseSendLeaseFn               func(ctx context.Context, ticketID, leaseID string) error
	IncrementTurnCountFn             func(ctx context.Context, ticketID string) error
	SetThreadIDsFn                   func(ctx context.Context, ticketID, chatThreadID string) error
	SwitchChatThreadFn               func(ctx context.Context, ticketID, fromThreadID, toThreadID, leaseID string) (bool, error)
	EnqueueInboundFn                 func(ctx context.Context, in ticket.SessionInboundEnqueue) (*ticket.SessionInbound, error)
	GetInboundByIDFn                 func(ctx context.Context, inboundID string) (*ticket.SessionInbound, error)
	ClaimInboundPendingFn            func(ctx context.Context, ticketID string, delivery ticket.SessionInboundDelivery) ([]ticket.SessionInbound, error)
	ClaimAllInboundPendingFn         func(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error)
	ListInboundPendingFn             func(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error)
	SetPendingInboundDeliveryFn      func(ctx context.Context, ticketID string, delivery ticket.SessionInboundDelivery) (int, error)
	UpdateInboundPendingFn           func(ctx context.Context, inboundID, content string, attachmentIDs *[]string) (*ticket.SessionInbound, error)
	CancelInboundPendingFn           func(ctx context.Context, inboundID string) error
	ListCancelledInboundMessageIDsFn func(ctx context.Context, ticketID string) ([]string, error)
	ListPendingInboundMessageIDsFn   func(ctx context.Context, ticketID string) ([]string, error)
}

func (m *MockSessionStateRepository) Ensure(ctx context.Context, ticketID, chatThreadID string) error {
	if m.EnsureFn == nil {
		return nil
	}
	return m.EnsureFn(ctx, ticketID, chatThreadID)
}

func (m *MockSessionStateRepository) GetByTicketID(ctx context.Context, ticketID string) (*ticket.SessionState, error) {
	if m.GetByTicketIDFn == nil {
		return nil, nil
	}
	return m.GetByTicketIDFn(ctx, ticketID)
}

func (m *MockSessionStateRepository) AcquireSendLease(ctx context.Context, ticketID, accountID, leaseID string, timeout time.Duration) (ticket.SessionLeaseAcquireResult, error) {
	if m.AcquireSendLeaseFn == nil {
		return ticket.SessionLeaseAcquired, nil
	}
	return m.AcquireSendLeaseFn(ctx, ticketID, accountID, leaseID, timeout)
}

func (m *MockSessionStateRepository) TouchSendLease(ctx context.Context, ticketID, leaseID string) error {
	return nil
}

func (m *MockSessionStateRepository) ReleaseSendLease(ctx context.Context, ticketID, leaseID string) error {
	if m.ReleaseSendLeaseFn == nil {
		return nil
	}
	return m.ReleaseSendLeaseFn(ctx, ticketID, leaseID)
}

func (m *MockSessionStateRepository) IncrementTurnCount(ctx context.Context, ticketID string) error {
	if m.IncrementTurnCountFn == nil {
		return nil
	}
	return m.IncrementTurnCountFn(ctx, ticketID)
}

func (m *MockSessionStateRepository) SetThreadIDs(ctx context.Context, ticketID, chatThreadID string) error {
	if m.SetThreadIDsFn == nil {
		return nil
	}
	return m.SetThreadIDsFn(ctx, ticketID, chatThreadID)
}

func (m *MockSessionStateRepository) SwitchChatThread(ctx context.Context, ticketID, fromThreadID, toThreadID, leaseID string) (bool, error) {
	if m.SwitchChatThreadFn == nil {
		return true, nil
	}
	return m.SwitchChatThreadFn(ctx, ticketID, fromThreadID, toThreadID, leaseID)
}

func (m *MockSessionStateRepository) EnqueueInbound(ctx context.Context, in ticket.SessionInboundEnqueue) (*ticket.SessionInbound, error) {
	if m.EnqueueInboundFn == nil {
		return &ticket.SessionInbound{ID: "inbound-1", TicketID: in.TicketID, Delivery: in.Delivery, Content: in.Content, Status: ticket.SessionInboundPending}, nil
	}
	return m.EnqueueInboundFn(ctx, in)
}

func (m *MockSessionStateRepository) GetInboundByID(ctx context.Context, inboundID string) (*ticket.SessionInbound, error) {
	if m.GetInboundByIDFn == nil {
		return nil, nil
	}
	return m.GetInboundByIDFn(ctx, inboundID)
}

func (m *MockSessionStateRepository) ClaimInboundPending(ctx context.Context, ticketID string, delivery ticket.SessionInboundDelivery) ([]ticket.SessionInbound, error) {
	if m.ClaimInboundPendingFn == nil {
		return nil, nil
	}
	return m.ClaimInboundPendingFn(ctx, ticketID, delivery)
}

func (m *MockSessionStateRepository) ClaimAllInboundPending(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error) {
	if m.ClaimAllInboundPendingFn == nil {
		return nil, nil
	}
	return m.ClaimAllInboundPendingFn(ctx, ticketID)
}

func (m *MockSessionStateRepository) ListInboundPending(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error) {
	if m.ListInboundPendingFn == nil {
		return nil, nil
	}
	return m.ListInboundPendingFn(ctx, ticketID)
}

func (m *MockSessionStateRepository) SetPendingInboundDelivery(ctx context.Context, ticketID string, delivery ticket.SessionInboundDelivery) (int, error) {
	if m.SetPendingInboundDeliveryFn == nil {
		return 0, nil
	}
	return m.SetPendingInboundDeliveryFn(ctx, ticketID, delivery)
}

func (m *MockSessionStateRepository) UpdateInboundPending(ctx context.Context, inboundID, content string, attachmentIDs *[]string) (*ticket.SessionInbound, error) {
	if m.UpdateInboundPendingFn == nil {
		ids := []string{}
		if attachmentIDs != nil {
			ids = *attachmentIDs
		}
		return &ticket.SessionInbound{ID: inboundID, Content: content, AttachmentIDs: ids, Status: ticket.SessionInboundPending}, nil
	}
	return m.UpdateInboundPendingFn(ctx, inboundID, content, attachmentIDs)
}

func (m *MockSessionStateRepository) CancelInboundPending(ctx context.Context, inboundID string) error {
	if m.CancelInboundPendingFn == nil {
		return nil
	}
	return m.CancelInboundPendingFn(ctx, inboundID)
}

func (m *MockSessionStateRepository) ListCancelledInboundMessageIDs(ctx context.Context, ticketID string) ([]string, error) {
	if m.ListCancelledInboundMessageIDsFn == nil {
		return nil, nil
	}
	return m.ListCancelledInboundMessageIDsFn(ctx, ticketID)
}

func (m *MockSessionStateRepository) ListPendingInboundMessageIDs(ctx context.Context, ticketID string) ([]string, error) {
	if m.ListPendingInboundMessageIDsFn == nil {
		return nil, nil
	}
	return m.ListPendingInboundMessageIDsFn(ctx, ticketID)
}

var _ output.SessionStateRepository = (*MockSessionStateRepository)(nil)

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

type MockVCSAppClient struct {
	GetInstallationFn func(ctx context.Context, externalID string) (*vcs.Installation, error)
}

func (m *MockVCSAppClient) GetInstallation(ctx context.Context, externalID string) (*vcs.Installation, error) {
	return m.GetInstallationFn(ctx, externalID)
}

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

type MockVCSUserOAuthClient struct {
	AuthorizeURLFn                 func(state string) string
	ExchangeCodeFn                 func(ctx context.Context, code string) (*output.OAuthTokenResult, error)
	ListUserInstallationsFn        func(ctx context.Context, accessToken string) ([]vcs.Installation, error)
	ListInstallationRepositoriesFn func(ctx context.Context, accessToken, externalInstallationID string) ([]vcs.InstallationRepo, error)
	RefreshTokenFn                 func(ctx context.Context, refreshToken string) (*output.OAuthTokenResult, error)
}

func (m *MockVCSUserOAuthClient) RefreshToken(ctx context.Context, refreshToken string) (*output.OAuthTokenResult, error) {
	return m.RefreshTokenFn(ctx, refreshToken)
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
func (m *MockVCSUserOAuthClient) ListBranches(_ context.Context, _, _, _ string) ([]string, error) {
	return nil, nil
}

type MockVCSUserTokenService struct {
	AccessTokenFn func(ctx context.Context, accountID string) (string, error)
}

func (m *MockVCSUserTokenService) AccessToken(ctx context.Context, accountID string) (string, error) {
	return m.AccessTokenFn(ctx, accountID)
}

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

type MockVCSRepositoryLinkRepository struct {
	CreateFn                       func(ctx context.Context, link vcs.RepositoryLink) (string, error)
	ListByProjectFn                func(ctx context.Context, projectID string) ([]vcs.RepositoryLink, error)
	ListByProjectWithRepoFn        func(ctx context.Context, projectID string) ([]vcs.RepositoryLinkWithRepo, error)
	RemoveFn                       func(ctx context.Context, id string) error
	GetByIDFn                      func(ctx context.Context, id string) (*vcs.RepositoryLink, error)
	ExistsByProjectAndRepositoryFn func(ctx context.Context, projectID, repositoryID string) (bool, error)
	GetProjectIDByRepositoryIDFn   func(ctx context.Context, repositoryID string) (string, error)
	ListProjectIDsByRepositoryIDFn func(ctx context.Context, repositoryID string) ([]string, error)
	CountByOrganizationFn          func(ctx context.Context, organizationID string) (int64, error)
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
func (m *MockVCSRepositoryLinkRepository) GetByID(ctx context.Context, id string) (*vcs.RepositoryLink, error) {
	if m.GetByIDFn == nil {
		return nil, nil
	}
	return m.GetByIDFn(ctx, id)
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
func (m *MockVCSRepositoryLinkRepository) ListProjectIDsByRepositoryID(ctx context.Context, repositoryID string) ([]string, error) {
	if m.ListProjectIDsByRepositoryIDFn == nil {
		return nil, nil
	}
	return m.ListProjectIDsByRepositoryIDFn(ctx, repositoryID)
}
func (m *MockVCSRepositoryLinkRepository) UpdateDefaultBranch(_ context.Context, _, _ string) error {
	return nil
}
func (m *MockVCSRepositoryLinkRepository) CountByOrganization(ctx context.Context, organizationID string) (int64, error) {
	if m.CountByOrganizationFn != nil {
		return m.CountByOrganizationFn(ctx, organizationID)
	}
	return 0, nil
}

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
	CompareBranchesFn      func(ctx context.Context, owner, repo, base, head string) (ahead, behind int, err error)
	GetPRFn                func(ctx context.Context, owner, repo string, prNumber int) (*vcs.PullRequest, error)
	CreatePRFn             func(ctx context.Context, owner, repo string, input vcs.CreatePRInput) (*vcs.PullRequest, error)
	UpdatePRFn             func(ctx context.Context, owner, repo string, prNumber int, input vcs.UpdatePRInput) error
	MergePRFn              func(ctx context.Context, owner, repo string, prNumber int, method vcs.MergeMethod) error
	ClosePRFn              func(ctx context.Context, owner, repo string, prNumber int) error
	ListOpenPullRequestsFn func(ctx context.Context, owner, repo string, opts output.ListOpenPROpts) ([]vcs.PullRequest, error)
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
	ArchiveURLAtFn   func(ctx context.Context, owner, repo, ref string) (string, error)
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
func (m *MockVCSProvider) CompareBranches(ctx context.Context, owner, repo, base, head string) (ahead, behind int, err error) {
	if m.CompareBranchesFn == nil {
		return 0, 0, nil
	}
	return m.CompareBranchesFn(ctx, owner, repo, base, head)
}
func (m *MockVCSProvider) GetPR(ctx context.Context, owner, repo string, prNumber int) (*vcs.PullRequest, error) {
	return m.GetPRFn(ctx, owner, repo, prNumber)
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
func (m *MockVCSProvider) ListOpenPullRequests(ctx context.Context, owner, repo string, opts output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	if m.ListOpenPullRequestsFn == nil {
		return nil, nil
	}
	return m.ListOpenPullRequestsFn(ctx, owner, repo, opts)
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
func (m *MockVCSProvider) ArchiveURLAt(ctx context.Context, owner, repo, ref string) (string, error) {
	if m.ArchiveURLAtFn == nil {
		return "", nil
	}
	return m.ArchiveURLAtFn(ctx, owner, repo, ref)
}

type MockVCSProviderRegistry struct {
	ForInstallationFn func(ctx context.Context, installationID string) (output.VCSProvider, error)
}

func (m *MockVCSProviderRegistry) ForInstallation(ctx context.Context, installationID string) (output.VCSProvider, error) {
	return m.ForInstallationFn(ctx, installationID)
}

type MockOrgRoleRepository struct {
	ListRolesFn      func(ctx context.Context) ([]organization.Role, error)
	GetRoleByNameFn  func(ctx context.Context, name string) (*organization.Role, error)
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

type MockProjectMemberRepository struct {
	AddFn                  func(ctx context.Context, member project.Member) error
	RemoveFn               func(ctx context.Context, projectID, accountID string) error
	RemoveByOrganizationFn func(ctx context.Context, accountID string) error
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
func (m *MockProjectMemberRepository) RemoveByOrganization(ctx context.Context, accountID string) error {
	if m.RemoveByOrganizationFn != nil {
		return m.RemoveByOrganizationFn(ctx, accountID)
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

type MockProjectRoleRepository struct {
	ListRolesFn      func(ctx context.Context) ([]project.Role, error)
	GetRoleByNameFn  func(ctx context.Context, name string) (*project.Role, error)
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

type MockInviteTokenRepository struct {
	CreateFn                    func(ctx context.Context, token invite.InviteToken) error
	GetByTokenFn                func(ctx context.Context, token string) (*invite.InviteToken, error)
	ListPendingByOrganizationFn func(ctx context.Context) ([]invite.InviteToken, error)
	DeletePendingByIDFn         func(ctx context.Context, inviteID string) (bool, error)
	MarkUsedFn                  func(ctx context.Context, token string, acceptedBy string) (bool, error)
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
func (m *MockInviteTokenRepository) ListPendingByOrganization(ctx context.Context) ([]invite.InviteToken, error) {
	if m.ListPendingByOrganizationFn != nil {
		return m.ListPendingByOrganizationFn(ctx)
	}
	return nil, nil
}
func (m *MockInviteTokenRepository) DeletePendingByID(ctx context.Context, inviteID string) (bool, error) {
	if m.DeletePendingByIDFn != nil {
		return m.DeletePendingByIDFn(ctx, inviteID)
	}
	return false, nil
}
func (m *MockInviteTokenRepository) MarkUsed(ctx context.Context, token string, acceptedBy string) (bool, error) {
	if m.MarkUsedFn != nil {
		return m.MarkUsedFn(ctx, token, acceptedBy)
	}
	return true, nil
}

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

type MockEmailSender struct {
	SendFn func(ctx context.Context, msg output.EmailMessage) error
}

func (m *MockEmailSender) Send(ctx context.Context, msg output.EmailMessage) error {
	if m.SendFn != nil {
		return m.SendFn(ctx, msg)
	}
	return nil
}

type MockTemplateRepository struct {
	CreateFn                   func(ctx context.Context, t template.Template) (string, error)
	GetByIDFn                  func(ctx context.Context, id string) (*template.Template, error)
	GetLatestByPackageIDFn     func(ctx context.Context, packageID string) (*template.Template, error)
	GetByPackageIDAndVersionFn func(ctx context.Context, packageID string, version int) (*template.Template, error)
	ListLatestFn               func(ctx context.Context, stacksFilter template.Stacks, offset, limit int) ([]template.Template, int, error)
	ListVersionsFn             func(ctx context.Context, packageID string) ([]template.Template, error)
	DeprecateFn                func(ctx context.Context, packageID string) error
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

type MockOrgAgentRepository struct {
	CreateFn             func(ctx context.Context, agent organization.Agent) (string, error)
	GetByIDFn            func(ctx context.Context, id string) (*organization.Agent, error)
	ListByOrganizationFn func(ctx context.Context) ([]organization.Agent, error)
	UpdateFn             func(ctx context.Context, agent organization.Agent) error
	DeleteFn             func(ctx context.Context, id string) error
	LinkSkillFn          func(ctx context.Context, agentID, skillID string) error
	UnlinkSkillFn        func(ctx context.Context, agentID, skillID string) error
	ListSkillIDsFn       func(ctx context.Context, agentID string) ([]string, error)
}

func (m *MockOrgAgentRepository) Create(ctx context.Context, agent organization.Agent) (string, error) {
	if m.CreateFn != nil {
		return m.CreateFn(ctx, agent)
	}
	return "", nil
}
func (m *MockOrgAgentRepository) GetByID(ctx context.Context, id string) (*organization.Agent, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *MockOrgAgentRepository) ListByOrganization(ctx context.Context) ([]organization.Agent, error) {
	if m.ListByOrganizationFn != nil {
		return m.ListByOrganizationFn(ctx)
	}
	return nil, nil
}
func (m *MockOrgAgentRepository) Update(ctx context.Context, agent organization.Agent) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, agent)
	}
	return nil
}
func (m *MockOrgAgentRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, id)
	}
	return nil
}
func (m *MockOrgAgentRepository) LinkSkill(ctx context.Context, agentID, skillID string) error {
	if m.LinkSkillFn != nil {
		return m.LinkSkillFn(ctx, agentID, skillID)
	}
	return nil
}
func (m *MockOrgAgentRepository) UnlinkSkill(ctx context.Context, agentID, skillID string) error {
	if m.UnlinkSkillFn != nil {
		return m.UnlinkSkillFn(ctx, agentID, skillID)
	}
	return nil
}
func (m *MockOrgAgentRepository) ListSkillIDs(ctx context.Context, agentID string) ([]string, error) {
	if m.ListSkillIDsFn != nil {
		return m.ListSkillIDsFn(ctx, agentID)
	}
	return nil, nil
}

var _ output.OrgAgentRepository = (*MockOrgAgentRepository)(nil)

type MockOrgSkillRepository struct {
	CreateFn             func(ctx context.Context, skill organization.Skill) (string, error)
	GetByIDFn            func(ctx context.Context, id string) (*organization.Skill, error)
	ListByOrganizationFn func(ctx context.Context) ([]organization.Skill, error)
	UpdateFn             func(ctx context.Context, skill organization.Skill) error
	DeleteFn             func(ctx context.Context, id string) error
}

func (m *MockOrgSkillRepository) Create(ctx context.Context, skill organization.Skill) (string, error) {
	if m.CreateFn != nil {
		return m.CreateFn(ctx, skill)
	}
	return "", nil
}
func (m *MockOrgSkillRepository) GetByID(ctx context.Context, id string) (*organization.Skill, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *MockOrgSkillRepository) ListByOrganization(ctx context.Context) ([]organization.Skill, error) {
	if m.ListByOrganizationFn != nil {
		return m.ListByOrganizationFn(ctx)
	}
	return nil, nil
}
func (m *MockOrgSkillRepository) Update(ctx context.Context, skill organization.Skill) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, skill)
	}
	return nil
}
func (m *MockOrgSkillRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, id)
	}
	return nil
}

var _ output.OrgSkillRepository = (*MockOrgSkillRepository)(nil)

type MockOrgDirectiveRepository struct {
	CreateFn             func(ctx context.Context, directive organization.Directive) (string, error)
	GetByIDFn            func(ctx context.Context, id string) (*organization.Directive, error)
	ListByOrganizationFn func(ctx context.Context) ([]organization.Directive, error)
	UpdateFn             func(ctx context.Context, directive organization.Directive) error
	DeleteFn             func(ctx context.Context, id string) error
}

func (m *MockOrgDirectiveRepository) Create(ctx context.Context, directive organization.Directive) (string, error) {
	if m.CreateFn != nil {
		return m.CreateFn(ctx, directive)
	}
	return "", nil
}
func (m *MockOrgDirectiveRepository) GetByID(ctx context.Context, id string) (*organization.Directive, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *MockOrgDirectiveRepository) ListByOrganization(ctx context.Context) ([]organization.Directive, error) {
	if m.ListByOrganizationFn != nil {
		return m.ListByOrganizationFn(ctx)
	}
	return nil, nil
}
func (m *MockOrgDirectiveRepository) Update(ctx context.Context, directive organization.Directive) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, directive)
	}
	return nil
}
func (m *MockOrgDirectiveRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, id)
	}
	return nil
}

var _ output.OrgDirectiveRepository = (*MockOrgDirectiveRepository)(nil)

type MockTicketAgentRepository struct {
	GetByTicketIDFn       func(ctx context.Context, ticketID string) (*ticket.TicketAgent, error)
	SetAssignmentFn       func(ctx context.Context, ticketID string, agentID *string) error
	HasActiveAssignmentFn func(ctx context.Context, ticketID string) (bool, error)
}

func (m *MockTicketAgentRepository) GetByTicketID(ctx context.Context, ticketID string) (*ticket.TicketAgent, error) {
	if m.GetByTicketIDFn != nil {
		return m.GetByTicketIDFn(ctx, ticketID)
	}
	return nil, nil
}
func (m *MockTicketAgentRepository) SetAssignment(ctx context.Context, ticketID string, agentID *string) error {
	if m.SetAssignmentFn != nil {
		return m.SetAssignmentFn(ctx, ticketID, agentID)
	}
	return nil
}
func (m *MockTicketAgentRepository) HasActiveAssignment(ctx context.Context, ticketID string) (bool, error) {
	if m.HasActiveAssignmentFn != nil {
		return m.HasActiveAssignmentFn(ctx, ticketID)
	}
	return false, nil
}

var _ output.TicketAgentRepository = (*MockTicketAgentRepository)(nil)

type MockTicketMemberRepository struct {
	ListByTicketIDFn           func(ctx context.Context, ticketID string) ([]ticket.TicketMember, error)
	ListAccountIDsByTicketIDFn func(ctx context.Context, ticketID string) ([]string, error)
	AddFn                      func(ctx context.Context, ticketID, accountID string) error
	RemoveFn                   func(ctx context.Context, ticketID, accountID string) error
}

func (m *MockTicketMemberRepository) ListByTicketID(ctx context.Context, ticketID string) ([]ticket.TicketMember, error) {
	if m.ListByTicketIDFn != nil {
		return m.ListByTicketIDFn(ctx, ticketID)
	}
	return nil, nil
}
func (m *MockTicketMemberRepository) ListAccountIDsByTicketID(ctx context.Context, ticketID string) ([]string, error) {
	if m.ListAccountIDsByTicketIDFn != nil {
		return m.ListAccountIDsByTicketIDFn(ctx, ticketID)
	}
	return nil, nil
}
func (m *MockTicketMemberRepository) Add(ctx context.Context, ticketID, accountID string) error {
	if m.AddFn != nil {
		return m.AddFn(ctx, ticketID, accountID)
	}
	return nil
}
func (m *MockTicketMemberRepository) Remove(ctx context.Context, ticketID, accountID string) error {
	if m.RemoveFn != nil {
		return m.RemoveFn(ctx, ticketID, accountID)
	}
	return nil
}

var _ output.TicketMemberRepository = (*MockTicketMemberRepository)(nil)

// MockJobQueue stubs output.JobQueue. Only the methods a test needs are
// wired via func fields; the rest return zero values.
type MockJobQueue struct {
	EnqueueFn    func(context.Context, job.Job) (job.Job, error)
	ListByKeysFn func(ctx context.Context, keys []string, activeOnly bool) ([]job.Job, error)
	CancelFn     func(ctx context.Context, jobID string) error
}

func (m *MockJobQueue) Enqueue(ctx context.Context, j job.Job) (job.Job, error) {
	if m.EnqueueFn != nil {
		return m.EnqueueFn(ctx, j)
	}
	return job.Job{}, nil
}
func (m *MockJobQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}
func (m *MockJobQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}
func (m *MockJobQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	return nil
}
func (m *MockJobQueue) Fail(context.Context, job.Lease, string, time.Time) error   { return nil }
func (m *MockJobQueue) Snooze(context.Context, job.Lease, string, time.Time) error { return nil }
func (m *MockJobQueue) Cancel(ctx context.Context, jobID string) error {
	if m.CancelFn != nil {
		return m.CancelFn(ctx, jobID)
	}
	return nil
}
func (m *MockJobQueue) ListByKeys(ctx context.Context, keys []string, activeOnly bool) ([]job.Job, error) {
	if m.ListByKeysFn != nil {
		return m.ListByKeysFn(ctx, keys, activeOnly)
	}
	return nil, nil
}
func (m *MockJobQueue) GetByID(context.Context, string) (*job.Job, error) { return nil, nil }
func (m *MockJobQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (m *MockJobQueue) TouchActivityBatch(context.Context, []string) error { return nil }

var _ output.JobQueue = (*MockJobQueue)(nil)

type MockEnvironmentRepository struct {
	GetByIDFn                      func(ctx context.Context, id string) (*environment.Environment, error)
	GetActiveByTicketIDFn          func(ctx context.Context, ticketID string) (*environment.Environment, error)
	ListFn                         func(ctx context.Context, filter output.EnvironmentListFilter) ([]environment.Environment, int, error)
	ListEndpointsByEnvironmentIDFn func(ctx context.Context, environmentID string) ([]environment.Endpoint, error)
	ReplaceEndpointsFn             func(ctx context.Context, environmentID string, endpoints []environment.Endpoint) error
	UpdateFn                       func(ctx context.Context, env environment.Environment) error
	SetPhaseFn                     func(ctx context.Context, id string, phase environment.Phase) error
	PhasesRecorded                 []environment.Phase
	EndpointsRecorded              []environment.Endpoint
}

func (m *MockEnvironmentRepository) Insert(context.Context, environment.Environment) (*environment.Environment, error) {
	return nil, nil
}
func (m *MockEnvironmentRepository) GetByID(ctx context.Context, id string) (*environment.Environment, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *MockEnvironmentRepository) GetActiveByTicketID(ctx context.Context, ticketID string) (*environment.Environment, error) {
	if m.GetActiveByTicketIDFn != nil {
		return m.GetActiveByTicketIDFn(ctx, ticketID)
	}
	return nil, nil
}
func (m *MockEnvironmentRepository) List(ctx context.Context, filter output.EnvironmentListFilter) ([]environment.Environment, int, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx, filter)
	}
	return nil, 0, nil
}
func (m *MockEnvironmentRepository) Update(ctx context.Context, env environment.Environment) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, env)
	}
	return nil
}
func (m *MockEnvironmentRepository) SetPhase(ctx context.Context, id string, phase environment.Phase) error {
	m.PhasesRecorded = append(m.PhasesRecorded, phase)
	if m.SetPhaseFn != nil {
		return m.SetPhaseFn(ctx, id, phase)
	}
	return nil
}
func (m *MockEnvironmentRepository) ReplaceEndpoints(ctx context.Context, environmentID string, endpoints []environment.Endpoint) error {
	m.EndpointsRecorded = append([]environment.Endpoint(nil), endpoints...)
	if m.ReplaceEndpointsFn != nil {
		return m.ReplaceEndpointsFn(ctx, environmentID, endpoints)
	}
	return nil
}
func (m *MockEnvironmentRepository) ListEndpointsByEnvironmentID(ctx context.Context, environmentID string) ([]environment.Endpoint, error) {
	if m.ListEndpointsByEnvironmentIDFn != nil {
		return m.ListEndpointsByEnvironmentIDFn(ctx, environmentID)
	}
	return nil, nil
}
func (m *MockEnvironmentRepository) GetEndpoint(context.Context, string, string, int) (*environment.Endpoint, error) {
	return nil, nil
}
func (m *MockEnvironmentRepository) DeleteEndpointsByEnvironmentID(context.Context, string) error {
	return nil
}

var _ output.EnvironmentRepository = (*MockEnvironmentRepository)(nil)

type MockRepoImageBuildRepository struct {
	MarkSucceededFn func(context.Context, string, string) error
	GetLatestFn     func(ctx context.Context, repositoryID string) (*repoimagebuild.Build, error)
}

func (m *MockRepoImageBuildRepository) Upsert(context.Context, repoimagebuild.Build) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (m *MockRepoImageBuildRepository) MarkSucceeded(ctx context.Context, id, digest string) error {
	if m.MarkSucceededFn != nil {
		return m.MarkSucceededFn(ctx, id, digest)
	}
	return nil
}
func (m *MockRepoImageBuildRepository) MarkFailed(context.Context, string, string) error { return nil }
func (m *MockRepoImageBuildRepository) GetLatest(ctx context.Context, repositoryID string) (*repoimagebuild.Build, error) {
	if m.GetLatestFn != nil {
		return m.GetLatestFn(ctx, repositoryID)
	}
	return nil, nil
}
func (m *MockRepoImageBuildRepository) GetByFingerprint(context.Context, string, string) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (m *MockRepoImageBuildRepository) UpdateSmoke(context.Context, string, repoimagebuild.SmokeUpdate) error {
	return nil
}

var _ output.RepoImageBuildRepository = (*MockRepoImageBuildRepository)(nil)

type MockVariableRepository struct {
	ListByRepoFn       func(ctx context.Context, projectID, repositoryID string) ([]variable.Variable, error)
	GetByNameFn        func(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) (*variable.Variable, error)
	UpsertFn           func(ctx context.Context, v variable.Variable, targets []variable.ValueTarget) error
	DeleteFn           func(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) error
	ResolveInjectMapFn func(ctx context.Context, projectID, repositoryID string, target variable.ValueTarget, ticketID string) (map[string]string, error)
}

func (m *MockVariableRepository) ListByRepo(ctx context.Context, projectID, repositoryID string) ([]variable.Variable, error) {
	if m.ListByRepoFn != nil {
		return m.ListByRepoFn(ctx, projectID, repositoryID)
	}
	return nil, nil
}
func (m *MockVariableRepository) GetByName(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) (*variable.Variable, error) {
	if m.GetByNameFn != nil {
		return m.GetByNameFn(ctx, projectID, repositoryID, name, target)
	}
	return nil, nil
}
func (m *MockVariableRepository) Upsert(ctx context.Context, v variable.Variable, targets []variable.ValueTarget) error {
	if m.UpsertFn != nil {
		return m.UpsertFn(ctx, v, targets)
	}
	return nil
}
func (m *MockVariableRepository) Delete(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, projectID, repositoryID, name, target)
	}
	return nil
}
func (m *MockVariableRepository) ResolveInjectMap(ctx context.Context, projectID, repositoryID string, target variable.ValueTarget, ticketID string) (map[string]string, error) {
	if m.ResolveInjectMapFn != nil {
		return m.ResolveInjectMapFn(ctx, projectID, repositoryID, target, ticketID)
	}
	return map[string]string{}, nil
}

var _ output.VariableRepository = (*MockVariableRepository)(nil)

type MockTicketVariableOverlayRepository struct {
	ListByTicketFn   func(ctx context.Context, ticketID string) ([]variable.Overlay, error)
	UpsertFn         func(ctx context.Context, o variable.Overlay) error
	DeleteFn         func(ctx context.Context, ticketID, repositoryID, name string, target variable.ValueTarget) error
	DeleteByTicketFn func(ctx context.Context, ticketID string) error
}

func (m *MockTicketVariableOverlayRepository) ListByTicket(ctx context.Context, ticketID string) ([]variable.Overlay, error) {
	if m.ListByTicketFn != nil {
		return m.ListByTicketFn(ctx, ticketID)
	}
	return nil, nil
}
func (m *MockTicketVariableOverlayRepository) Upsert(ctx context.Context, o variable.Overlay) error {
	if m.UpsertFn != nil {
		return m.UpsertFn(ctx, o)
	}
	return nil
}
func (m *MockTicketVariableOverlayRepository) Delete(ctx context.Context, ticketID, repositoryID, name string, target variable.ValueTarget) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, ticketID, repositoryID, name, target)
	}
	return nil
}
func (m *MockTicketVariableOverlayRepository) DeleteByTicket(ctx context.Context, ticketID string) error {
	if m.DeleteByTicketFn != nil {
		return m.DeleteByTicketFn(ctx, ticketID)
	}
	return nil
}

var _ output.TicketVariableOverlayRepository = (*MockTicketVariableOverlayRepository)(nil)

type MockNaokifileParser struct {
	ParseFn func(ctx context.Context, text []byte) (naokifile.ParseResult, error)
}

func (m *MockNaokifileParser) Parse(ctx context.Context, text []byte) (naokifile.ParseResult, error) {
	if m.ParseFn != nil {
		return m.ParseFn(ctx, text)
	}
	return naokifile.ParseResult{}, nil
}
func (m *MockNaokifileParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, nil }

var _ output.NaokifileParser = (*MockNaokifileParser)(nil)

type MockNaokifileRepository struct {
	GetByRepoIDFn             func(ctx context.Context, repoID string) (output.VirtualNaokifile, error)
	UpsertFn                  func(ctx context.Context, repoID string, content []byte) (output.VirtualNaokifile, error)
	EnsureUnconfiguredFn      func(ctx context.Context, repoID string) error
	SetWorkspaceStatusFn      func(ctx context.Context, repoID string, status naokifile.WorkspaceStatus, lastError string, markEvaluated bool) error
	GetWorkspaceFn            func(ctx context.Context, repoID string) (output.NaokifileWorkspace, error)
	ListWorkspacesByRepoIDsFn func(ctx context.Context, repoIDs []string) (map[string]output.NaokifileWorkspace, error)
	MarkSupersededFn          func(ctx context.Context, repoID string) error
	DeleteFn                  func(ctx context.Context, repoID string) error
}

func (m *MockNaokifileRepository) GetByRepoID(ctx context.Context, repoID string) (output.VirtualNaokifile, error) {
	if m.GetByRepoIDFn == nil {
		return output.VirtualNaokifile{}, output.ErrNaokifileNotFound
	}
	return m.GetByRepoIDFn(ctx, repoID)
}
func (m *MockNaokifileRepository) Upsert(ctx context.Context, repoID string, content []byte) (output.VirtualNaokifile, error) {
	if m.UpsertFn == nil {
		return output.VirtualNaokifile{RepoID: repoID, Content: content}, nil
	}
	return m.UpsertFn(ctx, repoID, content)
}
func (m *MockNaokifileRepository) EnsureUnconfigured(ctx context.Context, repoID string) error {
	if m.EnsureUnconfiguredFn == nil {
		return nil
	}
	return m.EnsureUnconfiguredFn(ctx, repoID)
}
func (m *MockNaokifileRepository) SetWorkspaceStatus(ctx context.Context, repoID string, status naokifile.WorkspaceStatus, lastError string, markEvaluated bool) error {
	if m.SetWorkspaceStatusFn == nil {
		return nil
	}
	return m.SetWorkspaceStatusFn(ctx, repoID, status, lastError, markEvaluated)
}
func (m *MockNaokifileRepository) GetWorkspace(ctx context.Context, repoID string) (output.NaokifileWorkspace, error) {
	if m.GetWorkspaceFn == nil {
		return output.NaokifileWorkspace{}, output.ErrNaokifileWorkspaceNotFound
	}
	return m.GetWorkspaceFn(ctx, repoID)
}
func (m *MockNaokifileRepository) ListWorkspacesByRepoIDs(ctx context.Context, repoIDs []string) (map[string]output.NaokifileWorkspace, error) {
	if m.ListWorkspacesByRepoIDsFn == nil {
		return map[string]output.NaokifileWorkspace{}, nil
	}
	return m.ListWorkspacesByRepoIDsFn(ctx, repoIDs)
}
func (m *MockNaokifileRepository) MarkSuperseded(ctx context.Context, repoID string) error {
	if m.MarkSupersededFn == nil {
		return nil
	}
	return m.MarkSupersededFn(ctx, repoID)
}
func (m *MockNaokifileRepository) Delete(ctx context.Context, repoID string) error {
	if m.DeleteFn == nil {
		return nil
	}
	return m.DeleteFn(ctx, repoID)
}

var _ output.NaokifileRepository = (*MockNaokifileRepository)(nil)

// MockEcosystem is the Ecosystems service as a stub: it declares nothing and
// refuses everything, which is what a use case test that never gets as far as
// provisioning needs. A test that does reach a provision should build its own fake
// with the answers it cares about, next to the assertions that read them.
//
// Declaring nothing is deliberate. A stub that declared every capability would let
// a use case ask for anything and hide exactly the branch that matters — the one
// where a driver cannot honour a field and the caller has to decide out loud.
type MockEcosystem struct {
	ProvisionFunc func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error)
	ExecFunc      func(context.Context, ecosystem.UnitRef, ecosystem.Command) (ecosystem.ExecResult, error)
	DestroyFunc   func(context.Context, ecosystem.EcosystemRef) error
	RenewFunc     func(context.Context, ecosystem.EcosystemRef, time.Duration) error
	Decl          ecosystem.Declaration
}

func (m *MockEcosystem) Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	if m.ProvisionFunc != nil {
		return m.ProvisionFunc(ctx, spec)
	}
	return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeUnavailable, "Provision", "mock ecosystem")
}

func (m *MockEcosystem) Inspect(_ context.Context, ref ecosystem.EcosystemRef) (ecosystem.Provisioned, error) {
	return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeNotFound, "Inspect", "mock ecosystem has no %q", ref)
}

func (m *MockEcosystem) Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	if m.ExecFunc != nil {
		return m.ExecFunc(ctx, ref, cmd)
	}
	return ecosystem.ExecResult{}, ecosystem.Errorf(ecosystem.CodeUnavailable, "Exec", "mock ecosystem")
}

func (m *MockEcosystem) Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error {
	if m.DestroyFunc != nil {
		return m.DestroyFunc(ctx, ref)
	}
	return nil
}

func (m *MockEcosystem) Renew(ctx context.Context, ref ecosystem.EcosystemRef, ttl time.Duration) error {
	if m.RenewFunc != nil {
		return m.RenewFunc(ctx, ref, ttl)
	}
	return nil
}

func (m *MockEcosystem) Declaration() ecosystem.Declaration {
	if m.Decl.Driver == "" {
		return ecosystem.Declaration{Driver: "mock-ecosystem"}
	}
	return m.Decl
}
