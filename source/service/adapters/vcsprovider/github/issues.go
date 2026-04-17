package github

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/vcs"

	gh "github.com/google/go-github/v68/github"
)

func (p *Provider) GetIssue(ctx context.Context, owner, repo string, number int) (*vcs.Issue, error) {
	issue, _, err := p.client.Issues.Get(ctx, owner, repo, number)
	if err != nil {
		return nil, fmt.Errorf("get issue #%d %s/%s: %w", number, owner, repo, err)
	}
	return mapIssue(issue), nil
}

func (p *Provider) ListIssueComments(ctx context.Context, owner, repo string, number int) ([]vcs.IssueComment, error) {
	comments, _, err := p.client.Issues.ListComments(ctx, owner, repo, number, nil)
	if err != nil {
		return nil, fmt.Errorf("list comments for issue #%d %s/%s: %w", number, owner, repo, err)
	}
	out := make([]vcs.IssueComment, len(comments))
	for i, c := range comments {
		out[i] = mapIssueComment(c)
	}
	return out, nil
}

// CreateIssueComment posts a comment as the installation identity (the bot).
// There is no per-user variant: sync flows attribute to the bot and rely on
// the comment body to carry the originating user's name when needed.
func (p *Provider) CreateIssueComment(ctx context.Context, owner, repo string, number int, body string) (*vcs.IssueComment, error) {
	comment, _, err := p.client.Issues.CreateComment(ctx, owner, repo, number, &gh.IssueComment{
		Body: gh.Ptr(body),
	})
	if err != nil {
		return nil, fmt.Errorf("create comment on issue #%d %s/%s: %w", number, owner, repo, err)
	}
	c := mapIssueComment(comment)
	return &c, nil
}
