package tools

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/application/utilities/tools/workspaces"
	"naokiagents/service/core/ports/output"
)

type (
	Host = workspaces.Host
	Tool = agentloopsvc.Tool
)

const (
	WorkspacePath      = core.WorkspacePath
	MaxResultBytes     = core.MaxResultBytes
	TruncationSentinel = core.TruncationSentinel
)

// NewHost routes workspace-bound tools through an environments group.
func NewHost(group output.EnvironmentsGroup) *Host {
	return workspaces.New(group)
}

// TruncateContent trims tool output to MaxResultBytes.
func TruncateContent(s string) string { return core.TruncateContent(s) }
