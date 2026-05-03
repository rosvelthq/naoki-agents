package process

import (
	"context"

	"naokiagents/service/core/application/usecases/tickets/execution/tools"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

// Loop is the seam between the process step (workspace + container
// lifecycle) and the agentic loop adapter. The process package owns
// everything outside the loop; the loop owns LLM calls, tool dispatch
// ordering, and stop-condition bookkeeping.
type Loop interface {
	Run(ctx context.Context, in LoopInput) (LoopResult, error)
}

// WorkspaceDescriptor is the per-workspace catalog the prompt builder
// uses to enumerate available workspaces in the system message. Names
// match the dispatcher's binding keys — the agent passes one of these
// names as the `workspace` argument on every workspace-bound tool.
type WorkspaceDescriptor struct {
	Name          string
	FullName      string
	DefaultBranch string
	Workflows     []string
}

// LoopInput carries everything the loop needs to drive one attempt.
// The dispatcher routes tool calls across one or more workspace
// containers; the loop never touches [output.ContainerRuntime] directly.
type LoopInput struct {
	// Dispatcher executes one tool call inside the right container.
	// Routes by the tool's `workspace` argument.
	Dispatcher *tools.Dispatcher

	// Workspaces is the per-workspace descriptor list, one entry per
	// container the dispatcher knows about, in deterministic order.
	// The prompt builder renders this as the `## Workspaces` catalog.
	Workspaces []WorkspaceDescriptor

	// Ticket is the target ticket. Title + description seed the system
	// prompt.
	Ticket *ticket.Ticket

	// EvaluationSummary is the prior MEDIUM_OR_LOWER evaluation's
	// Summary text, used as the implementation plan in the system
	// prompt. Empty when EvaluationRef was nil on the Command.
	EvaluationSummary string
}

// LoopResult is what the loop tells the process step about the
// attempt. Per-workspace diff capture happens in the process step;
// the loop reports counters and the stop reason.
type LoopResult struct {
	// StoppedReason classifies why the loop exited. The process step
	// derives [ticketexecution.Status] from this value.
	StoppedReason ticketexecution.StoppedReason

	// IterationCount is the number of LLM round-trips the loop
	// performed.
	IterationCount int

	// TokensUsed is the cumulative prompt + completion token count
	// the provider reported across iterations.
	TokensUsed int

	// CostUSD is the loop's best estimate of provider spend, computed
	// against the adapter's pricing table.
	CostUSD float64

	// FinalMessage is the agent's last assistant content. Empty when
	// the loop exited on a budget / stall / error path before the
	// agent emitted a final turn.
	FinalMessage string
}
