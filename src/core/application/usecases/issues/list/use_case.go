package listissues

import (
	"context"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

type ListIssues struct {
	repo output.InternalIssueRepository
}

func NewListIssues(repo output.InternalIssueRepository) *ListIssues {
	return &ListIssues{repo: repo}
}

type Response struct {
	Issues     []issue.Issue
	NextCursor string // empty when no more results
}

func (uc *ListIssues) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("project_id is required")
	}

	opts, err := buildOptions(cmd)
	if err != nil {
		return Response{}, err
	}

	issues, err := uc.repo.ListByProject(ctx, cmd.ProjectID, opts)
	if err != nil {
		return Response{}, fmt.Errorf("list issues: %w", err)
	}

	var nextCursor string
	if opts.Limit > 0 && len(issues) == opts.Limit {
		nextCursor = issues[len(issues)-1].ID
	}

	return Response{Issues: issues, NextCursor: nextCursor}, nil
}

func buildOptions(cmd Command) (output.ListIssuesOptions, error) {
	var opts output.ListIssuesOptions
	opts.Cursor = cmd.Cursor
	opts.Limit = cmd.Limit

	switch cmd.Sort {
	case "updated_at":
		opts.Sort = output.SortByUpdatedAt
	case "due_date":
		opts.Sort = output.SortByDueDate
	case "priority":
		opts.Sort = output.SortByPriority
	default:
		opts.Sort = output.SortByCreatedAt
	}

	if cmd.Status != "" {
		s := issue.Status(cmd.Status)
		opts.Filter.Status = &s
	}
	if cmd.Priority != "" {
		p := issue.ParsePriority(cmd.Priority)
		opts.Filter.Priority = &p
	}
	if cmd.Assignee != "" {
		opts.Filter.Assignee = &cmd.Assignee
	}
	if cmd.Label != "" {
		opts.Filter.Label = &cmd.Label
	}
	if cmd.Search != "" {
		opts.Filter.Search = &cmd.Search
	}
	if cmd.DueFrom != "" {
		t, err := time.Parse(time.RFC3339, cmd.DueFrom)
		if err != nil {
			return opts, fmt.Errorf("invalid due_from: %w", err)
		}
		opts.Filter.DueFrom = &t
	}
	if cmd.DueTo != "" {
		t, err := time.Parse(time.RFC3339, cmd.DueTo)
		if err != nil {
			return opts, fmt.Errorf("invalid due_to: %w", err)
		}
		opts.Filter.DueTo = &t
	}

	return opts, nil
}
