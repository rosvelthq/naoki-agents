package tools

import (
	"context"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/workspaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/services/ecosystem"
)

type (
	Host        = workspaces.Host
	Provisioner = workspaces.Provisioner
	Units       = workspaces.Units
	Tool        = agentloopsvc.Tool
	ToolOutput  = agentloopsvc.ToolOutput
)

const (
	WorkspacePath      = core.WorkspacePath
	MaxResultBytes     = core.MaxResultBytes
	TruncationSentinel = core.TruncationSentinel
)

// NewHost routes workspace-bound tools to units resolved by name.
func NewHost(svc Provisioner, units Units) *Host {
	return workspaces.New(svc, units)
}

// UnitsFrom is the Units of a name-to-ref map the caller already holds.
func UnitsFrom(units map[string]ecosystem.UnitRef) Units {
	return workspaces.UnitsFrom(units)
}

// Snapshot is the Units of a provisioned ecosystem, fixed at the moment Provision
// returned. Right for a boot path; a caller that outlives one call passes its own
// resolver so it can re-read.
func Snapshot(provisioned ecosystem.Provisioned) Units {
	return workspaces.Snapshot(provisioned)
}

// TruncateContent trims tool output to MaxResultBytes.
func TruncateContent(s string) string { return core.TruncateContent(s) }

// WithReader identifies one agent loop to native pod file tools for stale-write
// protection. Legacy exec-only environments intentionally have no such guard.
func WithReader(ctx context.Context, reader string) context.Context {
	return core.WithReader(ctx, reader)
}
