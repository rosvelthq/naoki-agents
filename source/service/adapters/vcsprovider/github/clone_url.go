package github

import (
	"context"
	"fmt"
)

// InstallationCloneURL returns an HTTPS clone URL with a fresh installation
// token embedded as basic-auth credentials. The token only reaches this
// repository. The URL is short-lived and must not be persisted or logged verbatim.
func (p *Provider) InstallationCloneURL(ctx context.Context, owner, repo string) (string, error) {
	if owner == "" || repo == "" {
		return "", fmt.Errorf("owner and repo are required")
	}
	token, err := p.tokenSource(ctx, repo)
	if err != nil {
		return "", fmt.Errorf("fetch installation token: %w", err)
	}
	return fmt.Sprintf("https://x-access-token:%s@github.com/%s/%s.git", token, owner, repo), nil
}
