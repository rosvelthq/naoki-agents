package ports

import (
	"context"
	"errors"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
)

var ErrIssueReturned = errors.New("issue should be returned to the author")

// ExecutionResult is the minimal result returned by a ResolutionEngine.
type ExecutionResult struct {
	Status     job.Status
	TokensUsed int64
}

type ResolutionEngine interface {
	Run(ctx context.Context, j *job.Job, issCtx issue.IssueContext, tools ToolProvider) (ExecutionResult, error)
}
