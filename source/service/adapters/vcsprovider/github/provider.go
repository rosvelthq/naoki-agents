package github

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"

	gh "github.com/google/go-github/v68/github"
)

const githubRepoDescriptionMaxLen = 350

func clampRepoDescription(desc string) string {
	desc = strings.TrimSpace(desc)
	if len([]rune(desc)) <= githubRepoDescriptionMaxLen {
		return desc
	}
	r := []rune(desc)
	return strings.TrimSpace(string(r[:githubRepoDescriptionMaxLen-1])) + "…"
}

var _ output.VCSProvider = (*Provider)(nil)

// tokenSourceFunc returns a fresh installation access token restricted to one
// repository of the installation. The Registry that constructed the Provider
// injects a closure so every call auto-renews through its cache.
type tokenSourceFunc func(ctx context.Context, repo string) (string, error)

// Provider is an authenticated GitHub API client scoped to one installation.
// Token management is handled by the Registry that creates this provider.
type Provider struct {
	client      *gh.Client
	tokenSource tokenSourceFunc
}

func newProvider(client *gh.Client, tokenSource tokenSourceFunc) *Provider {
	return &Provider{client: client, tokenSource: tokenSource}
}

// CreateRepository creates a repository under the installation account.
// owner is the org login for Organization installations, or empty for User
// installations (repo created for the token owner via POST /user/repos).
func (p *Provider) CreateRepository(ctx context.Context, owner string, input vcs.CreateRepoInput) (*vcs.CreatedRepo, error) {
	repo := &gh.Repository{
		Name:        gh.Ptr(input.Name),
		Description: gh.Ptr(clampRepoDescription(input.Description)),
		Private:     gh.Ptr(input.Private),
		AutoInit:    gh.Ptr(input.AutoInit),
	}

	created, _, err := p.client.Repositories.Create(ctx, owner, repo)
	if err != nil {
		var ghErr *gh.ErrorResponse
		if errors.As(err, &ghErr) && ghErr.Response.StatusCode == http.StatusUnprocessableEntity {
			for _, e := range ghErr.Errors {
				// GitHub reports a taken name either as already_exists or as a
				// custom error whose message says so.
				taken := e.Code == "already_exists" ||
					(e.Code == "custom" && strings.Contains(strings.ToLower(e.Message), "already exists"))
				if e.Field == "name" && taken {
					return nil, vcs.ErrRepoNameConflict
				}
			}
		}
		return nil, err
	}
	return mapCreatedRepo(created), nil
}
