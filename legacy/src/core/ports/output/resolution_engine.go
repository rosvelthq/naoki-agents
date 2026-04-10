package output

import (
	"context"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

type ResolutionEngine interface {
	Run(ctx context.Context, j *job.Job, issCtx issue.IssueContext, tools ToolProvider) (ports.ExecutionResult, error)
}
