package listcomments

import (
	"context"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

type ListComments struct {
	repo output.IssueCommentRepository
}

func NewListComments(repo output.IssueCommentRepository) *ListComments {
	return &ListComments{repo: repo}
}

type Response struct {
	Comments   []issue.Comment
	NextCursor string
}

func (uc *ListComments) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.IssueID == "" {
		return Response{}, fmt.Errorf("issue_id is required")
	}

	opts, err := buildOptions(cmd)
	if err != nil {
		return Response{}, err
	}

	comments, err := uc.repo.ListByIssue(ctx, cmd.IssueID, opts)
	if err != nil {
		return Response{}, fmt.Errorf("list comments: %w", err)
	}

	var nextCursor string
	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	if len(comments) == limit {
		nextCursor = comments[len(comments)-1].ID
	}

	return Response{Comments: comments, NextCursor: nextCursor}, nil
}

// ExecuteReplies lists replies to a specific parent comment.
func (uc *ListComments) ExecuteReplies(ctx context.Context, parentID string, cmd Command) (Response, error) {
	opts, err := buildOptions(cmd)
	if err != nil {
		return Response{}, err
	}

	comments, err := uc.repo.ListReplies(ctx, parentID, opts)
	if err != nil {
		return Response{}, fmt.Errorf("list replies: %w", err)
	}

	var nextCursor string
	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	if len(comments) == limit {
		nextCursor = comments[len(comments)-1].ID
	}

	return Response{Comments: comments, NextCursor: nextCursor}, nil
}

func buildOptions(cmd Command) (output.ListCommentsOptions, error) {
	var opts output.ListCommentsOptions
	opts.Cursor = cmd.Cursor
	opts.Limit = cmd.Limit

	if cmd.Kind != "" {
		k, err := issue.ParseCommentKind(cmd.Kind)
		if err != nil {
			return opts, err
		}
		opts.Filter.Kind = &k
	}
	if cmd.Role != "" {
		r, err := issue.ParseCommentRole(cmd.Role)
		if err != nil {
			return opts, err
		}
		opts.Filter.Role = &r
	}
	if cmd.Since != "" {
		t, err := time.Parse(time.RFC3339, cmd.Since)
		if err != nil {
			return opts, fmt.Errorf("invalid since: %w", err)
		}
		opts.Filter.Since = &t
	}

	return opts, nil
}
