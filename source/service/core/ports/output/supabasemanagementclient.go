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
	ListAPIKeys(ctx context.Context, accessToken, environmentRef string) ([]supabaseintegration.APIKey, error)
}
