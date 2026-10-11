// Package agentruntime defines the in-process contract for running an LLM
// agent loop. Hooks are synchronous today; an eventual remote adapter must
// turn the flow-controlling hooks (OnConversationAppend, PullInboundMessages,
// and ShouldStop) into ports.
package agentruntime

import (
	"context"
	"time"

	"naokiagents/platform/llm"
)

type Logger interface {
	Warn(msg string, kv ...any)
	Error(msg string, kv ...any)
}

type Loop interface {
	Run(context.Context, Input) (Result, error)
}

type Conversation []llm.Message

type Input struct {
	Conversation Conversation
	Tools        []Tool
	LLMClient    llm.Client
	Options      RunOptions
	Events       *RunEvents
}

type Result struct {
	StopReason     StopReason
	IterationCount int
	TokensUsed     int
	FinalMessage   string
	Model          string
}

type RunEvents struct {
	OnConversationAppend func(context.Context, llm.Message) error
	OnContentDelta       func(context.Context, string)
	OnTurn               func(context.Context, TurnEvent)
	OnToolCallAnnounced  func(context.Context, string, string)
	OnToolCall           func(context.Context, ToolCallEvent)
	OnToolResult         func(context.Context, ToolResultEvent)
	OnFinished           func(context.Context, Result)
	PullInboundMessages  func(context.Context) ([]llm.Message, error)
	ShouldStop           func(context.Context) (bool, error)
}

type TurnEvent struct {
	Iteration int
	Response  *llm.SendResponse
	Err       error
}
type ToolCallEvent struct {
	Iteration int
	Call      llm.ToolCall
	Tool      Tool
}
type ToolResultEvent struct {
	Iteration int
	Call      llm.ToolCall
	Tool      Tool
	Output    ToolOutput
	Err       error
}

type RunOptions struct {
	Model                                                string
	MaxIterations, MaxTokens                             int
	MaxWallClock                                         time.Duration
	MaxToolFailures, StallThreshold, NoProgressThreshold int
}

type Tool interface {
	Schema() llm.ToolSchema
	Execute(context.Context, llm.ToolCall) (ToolOutput, error)
	ToHumanString(llm.ToolCall) string
}

type ToolOutput struct {
	Content    string
	Abort      bool
	StopReason StopReason
}

func (o ToolOutput) ToHumanString() string {
	if o.StopReason != "" {
		return string(o.StopReason)
	}
	if o.Abort {
		return "aborted"
	}
	return "ok"
}

type StopReason string

const (
	StopDone             StopReason = "DONE"
	StopAwaitingUser     StopReason = "AWAITING_USER"
	StopGaveUp           StopReason = "GAVE_UP"
	StopBudgetTokens     StopReason = "BUDGET_TOKENS"
	StopBudgetIterations StopReason = "BUDGET_ITERATIONS"
	StopBudgetWallClock  StopReason = "BUDGET_WALL_CLOCK"
	StopStalled          StopReason = "STALLED"
	StopToolError        StopReason = "TOOL_ERROR"
	StopProviderError    StopReason = "PROVIDER_ERROR"
	StopPersistenceError StopReason = "PERSISTENCE_ERROR"
	StopCancelled        StopReason = "CANCELLED"
	StopInterrupted      StopReason = "INTERRUPTED"
)
