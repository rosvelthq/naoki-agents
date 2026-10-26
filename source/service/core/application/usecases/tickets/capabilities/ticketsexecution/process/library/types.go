package library

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

// Resolved is the workspace topology produced by preflight.
type Resolved struct {
	Ticket         *ticket.Ticket
	ProjectID      string
	OrganizationID string
	Workspaces     []interfaces.ExecWorkspace
}

// Session is a bootstrapped workspace environment.
type Session struct {
	Env interfaces.ExecWorkspace

	// Face is the unit's name inside its ecosystem — the endpoint container name
	// for a preview, the boot key for a legacy boot. It is carried separately
	// because an executor is a way to run a command and knows nothing else; the
	// name used to be read back off the pod handle.
	Face string

	// Ref is the opaque runtime id of the unit, which is how the Ecosystems
	// service addresses it. Face is a name inside the ecosystem; this is not.
	Ref string

	Pod        unit.Executor
	BranchName string
	BaseSHA    string
}

// ApplyLoopMetrics updates attempt fields from an agent loop result.
func ApplyLoopMetrics(att ticketexecution.Attempt, loop agentloopsvc.RunResult) ticketexecution.Attempt {
	completedAt := time.Now()
	stopped := ticketexecution.StoppedReason(loop.StopReason)
	att.Status = StatusForReason(stopped)
	att.IterationCount = loop.IterationCount
	att.TokensUsed = loop.TokensUsed
	att.CostUSD = loop.CostUSD
	att.StoppedReason = stopped
	att.CompletedAt = &completedAt
	return att
}
