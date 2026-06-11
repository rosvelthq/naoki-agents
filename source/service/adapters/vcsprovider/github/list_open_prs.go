package github

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"

	gh "github.com/google/go-github/v68/github"
)

func (p *Provider) ListOpenPullRequests(ctx context.Context, owner, repo string, opts output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	listOpts := &gh.PullRequestListOptions{State: "open", ListOptions: gh.ListOptions{PerPage: 100}}
	var all []*gh.PullRequest
	for {
		prs, resp, err := p.client.PullRequests.List(ctx, owner, repo, listOpts)
		if err != nil {
			return nil, fmt.Errorf("list open PRs on %s/%s: %w", owner, repo, err)
		}
		all = append(all, prs...)
		if resp == nil || resp.NextPage == 0 {
			break
		}
		listOpts.Page = resp.NextPage
	}

	prefix := opts.HeadBranchPrefix
	out := make([]vcs.PullRequest, 0, len(all))
	for _, pr := range all {
		mapped := mapPullRequest(pr)
		if mapped == nil {
			continue
		}
		if prefix != "" && !strings.HasPrefix(mapped.HeadBranch, prefix) {
			continue
		}
		out = append(out, *mapped)
	}
	return out, nil
}
