package github

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/vcs"

	gh "github.com/google/go-github/v68/github"
)

func (p *Provider) GetPR(ctx context.Context, owner, repo string, prNumber int) (*vcs.PullRequest, error) {
	pr, _, err := p.client.PullRequests.Get(ctx, owner, repo, prNumber)
	if err != nil {
		return nil, fmt.Errorf("get PR #%d on %s/%s: %w", prNumber, owner, repo, err)
	}
	return mapPullRequest(pr), nil
}

func (p *Provider) CreatePR(ctx context.Context, owner, repo string, input vcs.CreatePRInput) (*vcs.PullRequest, error) {
	pr, _, err := p.client.PullRequests.Create(ctx, owner, repo, &gh.NewPullRequest{
		Title: gh.Ptr(input.Title),
		Body:  gh.Ptr(input.Body),
		Head:  gh.Ptr(input.HeadBranch),
		Base:  gh.Ptr(input.BaseBranch),
	})
	if err != nil {
		return nil, fmt.Errorf("create PR on %s/%s: %w", owner, repo, err)
	}
	return mapPullRequest(pr), nil
}

func (p *Provider) UpdatePR(ctx context.Context, owner, repo string, prNumber int, input vcs.UpdatePRInput) error {
	update := &gh.PullRequest{}
	if input.Title != nil {
		update.Title = input.Title
	}
	if input.Body != nil {
		update.Body = input.Body
	}
	_, _, err := p.client.PullRequests.Edit(ctx, owner, repo, prNumber, update)
	if err != nil {
		return fmt.Errorf("update PR #%d on %s/%s: %w", prNumber, owner, repo, err)
	}
	return nil
}

func (p *Provider) MergePR(ctx context.Context, owner, repo string, prNumber int, method vcs.MergeMethod) error {
	ghMethod := "merge"
	switch method {
	case vcs.MergeMethodSquash:
		ghMethod = "squash"
	case vcs.MergeMethodRebase:
		ghMethod = "rebase"
	}
	result, _, err := p.client.PullRequests.Merge(ctx, owner, repo, prNumber, "", &gh.PullRequestOptions{
		MergeMethod: ghMethod,
	})
	if err != nil {
		return fmt.Errorf("merge PR #%d on %s/%s: %w", prNumber, owner, repo, err)
	}
	if result == nil || !result.GetMerged() {
		message := ""
		if result != nil {
			message = result.GetMessage()
		}
		return &vcs.PullRequestNotMergedError{Message: message}
	}
	return nil
}

func (p *Provider) ClosePR(ctx context.Context, owner, repo string, prNumber int) error {
	_, _, err := p.client.PullRequests.Edit(ctx, owner, repo, prNumber, &gh.PullRequest{
		State: gh.Ptr("closed"),
	})
	if err != nil {
		return fmt.Errorf("close PR #%d on %s/%s: %w", prNumber, owner, repo, err)
	}
	return nil
}

func (p *Provider) ListPRFiles(ctx context.Context, owner, repo string, prNumber int) ([]vcs.PRFile, error) {
	files, _, err := p.client.PullRequests.ListFiles(ctx, owner, repo, prNumber, nil)
	if err != nil {
		return nil, fmt.Errorf("list files for PR #%d on %s/%s: %w", prNumber, owner, repo, err)
	}
	result := make([]vcs.PRFile, len(files))
	for i, f := range files {
		result[i] = vcs.PRFile{
			Filename: f.GetFilename(),
			Status:   mapFileStatus(f.GetStatus()),
			Patch:    f.GetPatch(),
		}
	}
	return result, nil
}
