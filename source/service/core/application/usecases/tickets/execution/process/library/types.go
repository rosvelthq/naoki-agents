package library

import (
	"fmt"
	"time"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// Resolved is the workspace topology produced by preflight.
type Resolved struct {
	Ticket         *ticket.Ticket
	ProjectID      string
	OrganizationID string
	Workspaces     []WorkspaceEnv
}

// WorkspaceEnv is one linked repo ready for bootstrap.
type WorkspaceEnv struct {
	Repo            vcs.Repository
	Owner           string
	Name            string
	ShortName       string
	Branch          string
	Provider        output.VCSProvider
	InstallationRID string
	Build           *repoimagebuild.Build
	Naoki           naokifile.Naokifile
	Env             *resolveenv.ResolvedRuntime
}

// GateFailure is a terminal preflight verdict (not a Go error).
type GateFailure struct {
	Reason ticketexecution.StoppedReason
	Note   string
}

// Session is a bootstrapped workspace environment.
type Session struct {
	Env         WorkspaceEnv
	Environment output.Environment
	BranchName  string
	BaseSHA     string
}

// BranchName is the execution feature branch for one ticket.
func BranchName(ticketID string) string {
	return fmt.Sprintf("naoki/exec/%s/1", ticketID)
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
