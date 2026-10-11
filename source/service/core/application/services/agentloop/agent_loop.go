package agentloop

import (
	"context"
	"time"

	"naokiagents/service/core/domain/llmusage"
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
	Events       *RunEvents
	// Usage attributes this turn for mandatory cost metering when the loop is
	// wrapped with [TrackUsage]. Empty attribution is still recorded as unattributed.
	Usage llmusage.Attribution
}

type RunEvents struct {
	OnConversationAppend func(ctx context.Context, msg output.LLMMessage) error
	OnContentDelta       func(ctx context.Context, delta string)
	OnTurn               func(ctx context.Context, ev TurnEvent)
	// OnToolCallAnnounced fires when the LLM stream first exposes a tool id+name,
	// before argument tokens finish (so UIs can show the chip during long writes).
	OnToolCallAnnounced func(ctx context.Context, callID, name string)
	OnToolCall          func(ctx context.Context, ev ToolCallEvent)
	OnToolResult        func(ctx context.Context, ev ToolResultEvent)
	OnFinished          func(ctx context.Context, result RunResult)
	// PullInboundMessages returns user messages to inject before the next LLM
	// call (session steering). Called once per iteration after cancel/budget checks.
	PullInboundMessages func(ctx context.Context) ([]output.LLMMessage, error)
	// OnLLMExchange reports one provider call for traceability: what was asked
	// and what came back, including the parts the thread never shows.
	//
	// It is separate from OnTurn, and the loop only assembles the payload when
	// something is listening, because an exchange carries the system prompt —
	// paying to build that on every iteration of every run, so it can be
	// discarded, is not a cost a trace should impose on runs that are not
	// being traced.
	OnLLMExchange func(ctx context.Context, ex output.LLMExchange)
}

// TurnEvent is one LLM SendMessage attempt (success or failure).
//
// LLMElapsed and ToolsElapsed split the iteration's wall clock so a slow run
// can be attributed instead of guessed: everything the loop spends is one of
// the two, plus the negligible bookkeeping between them. ToolsElapsed is zero
// on a turn that produced no tool calls.
type TurnEvent struct {
	Iteration    int
	Response     *output.LLMSendResponse // nil when Err != nil
	Err          error
	LLMElapsed   time.Duration
	ToolsElapsed time.Duration
}

type ToolCallEvent struct {
	Iteration int
	Call      output.LLMToolCall
	Tool      Tool // nil for unknown tool names
}

type ToolResultEvent struct {
	Iteration int
	Call      output.LLMToolCall
	Tool      Tool // nil for unknown tool names
	Output    ToolOutput
	Err       error // only Tool.Execute failures; nil for unknown tool
}

type RunOptions struct {
	Model               string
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
	ToHumanString(call output.LLMToolCall) string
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
)

type RunResult struct {
	StopReason     StopReason
	IterationCount int
	TokensUsed     int
	CostUSD        float64
	FinalMessage   string
	// Model is the resolved provider/model used for LLM calls in this run
	// (engine config merged with RunOptions). TrackUsage uses it when
	// Usage.Model / Options.Model were empty (job loops).
	Model string
	// CostScaled / Currency are this turn after FX (product canonical = USD).
	// CostUSD is the same catalog-derived amount represented for ticket-execution records.
	// Client SSE exposes credits only; cost fields stay server-side.
	CostScaled         int64
	Currency           string
	CreditsScaled      int64
	CreditsScaleFactor int64
	// Plate* are cumulative totals for Usage.PlateKind/PlateID after this turn
	// (filled by [TrackUsage] when metering is enabled).
	UsageTurnID        string
	PlateTokensUsed    int
	PlateCostScaled    int64
	PlateCurrency      string
	PlateCreditsScaled int64
}
