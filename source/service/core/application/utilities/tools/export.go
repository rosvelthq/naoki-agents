package tools

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/application/utilities/tools/workspaces"
	"naokiagents/service/core/ports/output"
)

type (
	Binding = workspaces.Binding
	Host    = workspaces.Host
	Tool    = agentloopsvc.Tool
)

const (
	WorkspacePath      = core.WorkspacePath
	MaxResultBytes     = core.MaxResultBytes
	TruncationSentinel = core.TruncationSentinel
)

// NewHost binds workspace names to container IDs for workspace-bound tools.
func NewHost(runtime output.ContainerRuntime, bindings []Binding) *Host {
	return workspaces.New(runtime, bindings)
}

// TruncateContent trims tool output to MaxResultBytes.
func TruncateContent(s string) string { return core.TruncateContent(s) }
