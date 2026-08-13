package output

import (
	"context"

	"naokiagents/service/core/domain/supabaseintegration"
)

type SupabaseOAuthExchange struct {
	Code         string
	CodeVerifier string
	RedirectURI  string
}

type SupabaseCreateProjectInput struct {
	OrganizationID   string
	Name             string
	Region           string
	DatabasePassword string
}

// SupabaseManagementClient talks to api.supabase.com on behalf of a connected user.
type SupabaseManagementClient interface {
	AuthorizeURL(state, codeChallenge string) string
	ExchangeCode(ctx context.Context, input SupabaseOAuthExchange) (supabaseintegration.TokenSet, error)
	RefreshToken(ctx context.Context, refreshToken string) (supabaseintegration.TokenSet, error)
	ListOrganizations(ctx context.Context, accessToken string) ([]supabaseintegration.RemoteOrganization, error)
	ListProjects(ctx context.Context, accessToken string) ([]supabaseintegration.RemoteProject, error)
	CreateProject(ctx context.Context, accessToken string, input SupabaseCreateProjectInput) (supabaseintegration.RemoteProject, error)
	CreateBranch(ctx context.Context, accessToken, projectRef, branchName string) (supabaseintegration.Branch, error)
	GetBranch(ctx context.Context, accessToken, projectRef, branchName string) (supabaseintegration.Branch, error)
	GetBranchConfig(ctx context.Context, accessToken, branchIDOrRef string) (supabaseintegration.BranchConfig, error)
	DeleteBranch(ctx context.Context, accessToken, branchIDOrRef string) error
	// GetProjectConfig reads a Management API project JSON document (e.g. "/config/auth").
	GetProjectConfig(ctx context.Context, accessToken, projectRef, path string) (map[string]any, error)
	// UpdateProjectConfig writes a Management API project JSON document (PATCH or PUT).
	UpdateProjectConfig(ctx context.Context, accessToken, method, projectRef, path string, body map[string]any) error
	ListAPIKeys(ctx context.Context, accessToken, environmentRef string) ([]supabaseintegration.APIKey, error)
}
