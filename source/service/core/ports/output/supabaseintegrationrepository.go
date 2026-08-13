package output

import (
	"context"
	"errors"
	"time"

	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/supabaseintegration"
)

type SupabaseOAuthStateInput struct {
	StateHash             []byte
	Verifier              string
	VerifierEncryptionKey string
	VerifierKeyID         string
	State                 supabaseintegration.OAuthState
}

type SupabaseConnectionTokens struct {
	State        supabaseintegration.OAuthState
	Tokens       supabaseintegration.TokenSet
	AccessKeyID  string
	RefreshKeyID string
	ExpiresAt    *time.Time
}

type SupabaseConnectionTokenSnapshot struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    *time.Time
	UpdatedAt    time.Time
}

var ErrSupabaseConnectionChanged = errors.New("supabase connection changed concurrently")

// SupabaseIntegrationRepository owns organization-scoped Supabase connection,
// project-link, and ticket-assignment persistence. Every method requires an
// explicit organization id because OAuth completion has no organization scope.
type SupabaseIntegrationRepository interface {
	IntegrationResourceRepository
	CreateOAuthState(ctx context.Context, input SupabaseOAuthStateInput) error
	ConsumeOAuthState(ctx context.Context, stateHash []byte, accountID, encryptionKey string) (supabaseintegration.OAuthState, string, error)
	SaveConnection(ctx context.Context, input SupabaseConnectionTokens, encryptionKey string) (supabaseintegration.Connection, error)
	ListConnections(ctx context.Context, organizationID string) ([]supabaseintegration.Connection, error)
	DisconnectConnection(ctx context.Context, organizationID, connectionID string) error
	ConnectionAccessToken(ctx context.Context, organizationID, connectionID, encryptionKey string) (string, error)
	ConnectionTokens(ctx context.Context, organizationID, connectionID, encryptionKey string) (SupabaseConnectionTokenSnapshot, error)
	SaveRefreshedConnectionTokens(ctx context.Context, organizationID, connectionID string, expectedUpdatedAt time.Time, tokens supabaseintegration.TokenSet, expiresAt *time.Time, encryptionKey, keyID string) error

	CreateProjectLink(ctx context.Context, resource integration.Resource, link supabaseintegration.ProjectLink) (supabaseintegration.ProjectLink, error)
	ListProjectLinks(ctx context.Context, organizationID, projectID string) ([]supabaseintegration.ProjectLink, error)
	GetProjectLink(ctx context.Context, organizationID, projectID, resourceID string) (*supabaseintegration.ProjectLink, error)
	RenameResource(ctx context.Context, organizationID, projectID, resourceID, slug, encryptionKey string) error
	UnlinkProject(ctx context.Context, organizationID, projectID, resourceID string) error

	EnsureTicketAssignments(ctx context.Context, organizationID, projectID, ticketID string) ([]supabaseintegration.Assignment, error)
	GetTicketAssignment(ctx context.Context, organizationID, resourceID, ticketID string) (*supabaseintegration.Assignment, error)
	GetTicketAssignmentByID(ctx context.Context, organizationID, assignmentID string) (*supabaseintegration.Assignment, error)
	MarkAssignmentProvisioning(ctx context.Context, organizationID, assignmentID string) error
	MarkAssignmentReady(ctx context.Context, organizationID, assignmentID string, branch supabaseintegration.Branch) error
	MarkAssignmentFailed(ctx context.Context, organizationID, assignmentID, errorCode string) error
	ListPendingAssignments(ctx context.Context, organizationID string, limit int) ([]supabaseintegration.Assignment, error)
}

type IntegrationResourceRepository interface {
	ListIntegrationResources(ctx context.Context, organizationID, projectID string) ([]integration.Resource, error)
	GetIntegrationResourceBySlug(ctx context.Context, organizationID, projectID, slug string) (*integration.Resource, error)
	GetIntegrationResourceByID(ctx context.Context, organizationID, projectID, id string) (*integration.Resource, error)
}
