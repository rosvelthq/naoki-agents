// Package unit is kept as a compatibility alias for the runtime tools port.
package unit

import runtimeunit "naokiagents/services/agentruntime/tools/unit"

type Result = runtimeunit.Result
type Executor = runtimeunit.Executor
type ToolResult = runtimeunit.ToolResult
type Tools = runtimeunit.Tools

var ErrToolUnsupported = runtimeunit.ErrToolUnsupported
