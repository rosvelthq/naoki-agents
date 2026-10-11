// Package tools retains the host aliases used by legacy callers.
package tools

import runtimetools "naokiagents/services/agentruntime/tools"

type Host = runtimetools.Host
type Provisioner = runtimetools.Provisioner
type Units = runtimetools.Units
type Tool = runtimetools.Tool

const (
	WorkspacePath      = runtimetools.WorkspacePath
	MaxResultBytes     = runtimetools.MaxResultBytes
	TruncationSentinel = runtimetools.TruncationSentinel
)

var NewHost = runtimetools.NewHost
var UnitsFrom = runtimetools.UnitsFrom
var Snapshot = runtimetools.Snapshot
var TruncateContent = runtimetools.TruncateContent
