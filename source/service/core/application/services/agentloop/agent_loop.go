package agentloop

import (
	"context"

	"naokiagents/platform/llm"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/services/agentruntime"
)

type Tool = agentruntime.Tool
type ToolOutput = agentruntime.ToolOutput
type StopReason = agentruntime.StopReason
type RunEvents = agentruntime.RunEvents
type TurnEvent = agentruntime.TurnEvent
type ToolCallEvent = agentruntime.ToolCallEvent
type ToolResultEvent = agentruntime.ToolResultEvent
type RunOptions = agentruntime.RunOptions
type Conversation = agentruntime.Conversation

const (
	StopDone             = agentruntime.StopDone
	StopAwaitingUser     = agentruntime.StopAwaitingUser
	StopGaveUp           = agentruntime.StopGaveUp
	StopBudgetTokens     = agentruntime.StopBudgetTokens
	StopBudgetIterations = agentruntime.StopBudgetIterations
	StopBudgetWallClock  = agentruntime.StopBudgetWallClock
	StopStalled          = agentruntime.StopStalled
	StopToolError        = agentruntime.StopToolError
	StopProviderError    = agentruntime.StopProviderError
	StopPersistenceError = agentruntime.StopPersistenceError
	StopCancelled        = agentruntime.StopCancelled
	StopInterrupted      = agentruntime.StopInterrupted
)

type AgentLoop interface {
	Run(context.Context, RunInput) (RunResult, error)
}

type RunInput struct {
	Conversation Conversation
	Tools        []Tool
	LLMClient    llm.Client
	Options      RunOptions
	Events       *RunEvents
	Usage        llmusage.Attribution
}

type RunResult struct {
	agentruntime.Result
	CostUSD            float64
	CostScaled         int64
	Currency           string
	CreditsScaled      int64
	CreditsScaleFactor int64
	UsageTurnID        string
	PlateTokensUsed    int
	PlateCostScaled    int64
	PlateCurrency      string
	PlateCreditsScaled int64
}

type ToolTraits struct {
	ReadOnlyTools      []string
	ProductiveTools    []string
	ProductivePathArgs []string
	PinnedTool         string
}

// NaokiToolTraits keeps Naoki-specific tool naming out of the runtime engine.
func NaokiToolTraits() ToolTraits {
	return ToolTraits{
		ReadOnlyTools:      []string{"read_file", "list_dir", "grep", "git_status", "git_diff", "web_search", "web_fetch", "http_request"},
		ProductiveTools:    []string{"read_file", "list_dir", "grep", "git_status", "git_diff"},
		ProductivePathArgs: []string{"path", "file"},
		PinnedTool:         "update_plan",
	}
}
