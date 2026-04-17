package github

import (
	"context"
	"fmt"

	gh "github.com/google/go-github/v68/github"
)

func (p *Provider) GetDefaultBranch(ctx context.Context, owner, repo string) (string, error) {
	r, _, err := p.client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return "", fmt.Errorf("get repository %s/%s: %w", owner, repo, err)
	}
	return r.GetDefaultBranch(), nil
}

func (p *Provider) CreateBranch(ctx context.Context, owner, repo, branchName, fromSHA string) error {
	ref := &gh.Reference{
		Ref:    gh.Ptr("refs/heads/" + branchName),
		Object: &gh.GitObject{SHA: gh.Ptr(fromSHA)},
	}
	_, _, err := p.client.Git.CreateRef(ctx, owner, repo, ref)
	if err != nil {
		return fmt.Errorf("create branch %s on %s/%s: %w", branchName, owner, repo, err)
	}
	return nil
}

func (p *Provider) DeleteBranch(ctx context.Context, owner, repo, branchName string) error {
	_, err := p.client.Git.DeleteRef(ctx, owner, repo, "refs/heads/"+branchName)
	if err != nil {
		return fmt.Errorf("delete branch %s on %s/%s: %w", branchName, owner, repo, err)
	}
	return nil
}
