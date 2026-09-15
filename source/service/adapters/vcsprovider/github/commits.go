package github

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/vcs"

	gh "github.com/google/go-github/v68/github"
)

func (p *Provider) GetLatestCommit(ctx context.Context, owner, repo, branch string) (*vcs.Commit, error) {
	commits, _, err := p.client.Repositories.ListCommits(ctx, owner, repo, &gh.CommitsListOptions{
		SHA:         branch,
		ListOptions: gh.ListOptions{PerPage: 1},
	})
	if err != nil {
		return nil, fmt.Errorf("list commits on %s/%s@%s: %w", owner, repo, branch, err)
	}
	if len(commits) == 0 {
		return nil, fmt.Errorf("no commits found on %s/%s@%s", owner, repo, branch)
	}
	return mapCommit(commits[0]), nil
}

func (p *Provider) CompareBranches(ctx context.Context, owner, repo, base, head string) (ahead, behind int, err error) {
	cmp, _, err := p.client.Repositories.CompareCommits(ctx, owner, repo, base, head, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("compare %s/%s %s...%s: %w", owner, repo, base, head, err)
	}
	if cmp == nil {
		return 0, 0, nil
	}
	return cmp.GetAheadBy(), cmp.GetBehindBy(), nil
}
