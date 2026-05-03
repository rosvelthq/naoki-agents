package github

import (
	"context"
	"fmt"
	"io"
	"net/http"

	gh "github.com/google/go-github/v68/github"
)

// TarballAt streams the repository archive at ref. GitHub's
// `GET /repos/{owner}/{repo}/tarball/{ref}` returns a 302 to a
// short-lived signed S3 URL whose body is the gzipped tar. go-github's
// GetArchiveLink resolves the redirect for us and hands back the
// signed URL; we then issue a plain HTTP GET — the redirect URL is
// pre-authenticated and rejects an Authorization header, so the
// fetch must NOT carry one.
func (p *Provider) TarballAt(ctx context.Context, owner, repo, ref string) (io.ReadCloser, error) {
	opts := &gh.RepositoryContentGetOptions{}
	if ref != "" {
		opts.Ref = ref
	}
	u, _, err := p.client.Repositories.GetArchiveLink(ctx, owner, repo, gh.Tarball, opts, 5)
	if err != nil {
		return nil, fmt.Errorf("github: get archive link %s/%s@%s: %w", owner, repo, ref, err)
	}
	if u == nil {
		return nil, fmt.Errorf("github: nil archive link for %s/%s@%s", owner, repo, ref)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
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
