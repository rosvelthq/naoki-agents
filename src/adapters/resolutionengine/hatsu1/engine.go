package hatsu1

import (
	"context"
	"encoding/json"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.ResolutionEngine = (*Engine)(nil)

type Engine struct {
	llm       output.LLMClient
	workspace output.WorkspaceManager
	jobQueue  output.JobQueue
	logger    output.Logger
	config    Config
}

func New(llm output.LLMClient, workspace output.WorkspaceManager, jobQueue output.JobQueue, logger output.Logger, config Config) *Engine {
	return &Engine{
		llm:       llm,
		workspace: workspace,
		jobQueue:  jobQueue,
		logger:    logger,
		config:    config,
	}
}

func (e *Engine) Run(ctx context.Context, j *job.Job, issCtx issue.IssueContext, tools output.ToolProvider) (ports.ExecutionResult, error) {
	log := e.logger.WithJob(j.ID)

	systemPrompt := buildSystemPrompt(issCtx)

	allTools := tools.ListTools()
	allTools = append(allTools, virtualTools()...)

	log.Info("starting hatsu1 loop",
		ports.F("model", e.config.Model),
		ports.F("max_iterations", e.config.MaxIterations),
		ports.F("token_budget", e.config.TokenBudget),
		ports.F("tool_count", len(allTools)),
	)

	if e.config.OverallTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.config.OverallTimeout)
		defer cancel()
	}

	status, totalTokens, err := e.runLoop(ctx, log, systemPrompt, allTools, tools)

	return ports.ExecutionResult{
		Status:     status,
		TokensUsed: totalTokens,
	}, err
}

func virtualTools() []tool.Tool {
	return []tool.Tool{
		{
			Name:        "done",
			Description: "Signal that the task is complete. Provide a summary of what was accomplished.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"summary": {
						"type": "string",
						"description": "Summary of what was accomplished"
					}
				},
				"required": ["summary"]
			}`)),
		},
		{
			Name:        "return_to_author",
			Description: "Signal that the task needs clarification from the author and cannot be completed as-is.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"reason": {
						"type": "string",
						"description": "Why the task needs to be returned to the author"
					}
				},
				"required": ["reason"]
			}`)),
		},
	}
}
