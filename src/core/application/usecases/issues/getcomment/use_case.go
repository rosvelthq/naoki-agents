package getcomment

import (
	"context"
	"fmt"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

type GetComment struct {
	repo output.IssueCommentRepository
}

func NewGetComment(repo output.IssueCommentRepository) *GetComment {
	return &GetComment{repo: repo}
}

func (uc *GetComment) Execute(ctx context.Context, id string) (issue.Comment, error) {
	c, err := uc.repo.Get(ctx, id)
	if err != nil {
		return issue.Comment{}, fmt.Errorf("get comment: %w", err)
	}
	return c, nil
}
