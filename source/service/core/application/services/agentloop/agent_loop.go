package agentloop

import (
	"context"
	"time"

	"naokiagents/service/core/ports/output"
)

type AgentLoop interface {
	Run(ctx context.Context, in RunInput) (RunResult, error)
}

type Conversation []output.LLMMessage

type RunInput struct {
	Conversation Conversation
	Tools        []Tool
	LLMClient    output.LLMClient
	Options      RunOptions
}

type RunOptions struct {
	MaxIterations       int
	MaxTokens           int
	MaxWallClock        time.Duration
	MaxToolFailures     int
	StallThreshold      int
	NoProgressThreshold int
}

type Tool interface {
	Schema() output.ToolSchema
	Execute(ctx context.Context, call output.LLMToolCall) (ToolOutput, error)
}

type ToolOutput struct {
	Content    string
	Abort      bool
	StopReason StopReason
}

type StopReason string

const (
	StopDone              StopReason = "DONE"
	StopGaveUp            StopReason = "GAVE_UP"
	StopBudgetTokens      StopReason = "BUDGET_TOKENS"
	StopBudgetIterations  StopReason = "BUDGET_ITERATIONS"
	StopBudgetWallClock   StopReason = "BUDGET_WALL_CLOCK"
	StopStalled           StopReason = "STALLED"
	StopToolError         StopReason = "TOOL_ERROR"
	StopProviderError     StopReason = "PROVIDER_ERROR"
	StopCancelled         StopReason = "CANCELLED"
)

type RunResult struct {
	StopReason     StopReason
	IterationCount int
	TokensUsed     int
	CostUSD        float64
	FinalMessage   string
}
