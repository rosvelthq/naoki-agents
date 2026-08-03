package github

import (
	"context"
	"fmt"
	"io"
	"net/http"

	gh "github.com/google/go-github/v68/github"
)

// ArchiveURLAt returns the short-lived, pre-authenticated archive URL for
// ref. GitHub's GetArchiveLink resolves the 302; the redirect target rejects
// Authorization headers, so callers must GET it bare.
func (p *Provider) ArchiveURLAt(ctx context.Context, owner, repo, ref string) (string, error) {
	opts := &gh.RepositoryContentGetOptions{}
	if ref != "" {
		opts.Ref = ref
	}
	u, _, err := p.client.Repositories.GetArchiveLink(ctx, owner, repo, gh.Tarball, opts, 5)
	if err != nil {
		return "", fmt.Errorf("github: get archive link %s/%s@%s: %w", owner, repo, ref, err)
	}
	if u == nil {
		return "", fmt.Errorf("github: nil archive link for %s/%s@%s", owner, repo, ref)
	}
	return u.String(), nil
}

// TarballAt streams the repository archive at ref. Prefer ArchiveURLAt when
// the consumer can download itself (smoke ECS task).
func (p *Provider) TarballAt(ctx context.Context, owner, repo, ref string) (io.ReadCloser, error) {
	rawURL, err := p.ArchiveURLAt(ctx, owner, repo, ref)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("github: archive request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: archive fetch: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("github: archive fetch %s/%s@%s: status %d", owner, repo, ref, resp.StatusCode)
	}
	return resp.Body, nil
}
