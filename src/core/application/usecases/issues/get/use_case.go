package getissue

import (
	"context"
	"fmt"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

type GetIssue struct {
	repo output.InternalIssueRepository
}

func NewGetIssue(repo output.InternalIssueRepository) *GetIssue {
	return &GetIssue{repo: repo}
}

func (uc *GetIssue) Execute(ctx context.Context, id string) (issue.Issue, error) {
	iss, err := uc.repo.Get(ctx, id)
	if err != nil {
		return issue.Issue{}, fmt.Errorf("get issue: %w", err)
	}
	return iss, nil
}
