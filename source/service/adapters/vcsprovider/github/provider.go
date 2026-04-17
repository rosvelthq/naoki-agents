package github

import (
	"context"

	"naokiagents/service/core/ports/output"

	gh "github.com/google/go-github/v68/github"
)

var _ output.VCSProvider = (*Provider)(nil)

// tokenSourceFunc returns a fresh installation access token. The Registry
// that constructed the Provider injects a closure so every call auto-renews
// through the shared cache rather than returning a stale string.
type tokenSourceFunc func(ctx context.Context) (string, error)

// Provider is an authenticated GitHub API client scoped to one installation.
// Token management is handled by the Registry that creates this provider.
type Provider struct {
	client      *gh.Client
	tokenSource tokenSourceFunc
}

func newProvider(client *gh.Client, tokenSource tokenSourceFunc) *Provider {
	return &Provider{client: client, tokenSource: tokenSource}
}
