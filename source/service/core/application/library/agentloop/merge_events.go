package agentloop

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/services/agentruntime"
)

// MergeRunEvents is the legacy spelling for agentruntime.MergeEvents.
func MergeRunEvents(parts ...agentloopsvc.RunEvents) *agentloopsvc.RunEvents {
	return agentruntime.MergeEvents(parts...)
}
