// Package tools provides workspace-neutral tools for an agent runtime.
package tools

import (
	"naokiagents/services/agentruntime"
	"naokiagents/services/agentruntime/tools/core"
	"naokiagents/services/agentruntime/tools/workspaces"
	"naokiagents/services/ecosystem"
)

type (
	Host        = workspaces.Host
	Provisioner = workspaces.Provisioner
	Units       = workspaces.Units
	Tool        = agentruntime.Tool
)

const (
	WorkspacePath      = core.WorkspacePath
	MaxResultBytes     = core.MaxResultBytes
	TruncationSentinel = core.TruncationSentinel
)

func NewHost(svc Provisioner, units Units) *Host { return workspaces.New(svc, units) }

func UnitsFrom(units map[string]ecosystem.UnitRef) Units { return workspaces.UnitsFrom(units) }

func Snapshot(provisioned ecosystem.Provisioned) Units { return workspaces.Snapshot(provisioned) }

func TruncateContent(s string) string { return core.TruncateContent(s) }
