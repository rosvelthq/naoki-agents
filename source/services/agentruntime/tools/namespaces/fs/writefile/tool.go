package writefile

import (
	agentlooptools "naokiagents/services/agentruntime/tools"
	"naokiagents/services/agentruntime/tools/core"
)

type Tool struct {
	host  core.Host
	guard WriteGuard
}

// WriteGuard is the host policy over written files; nil means none (tests).
type WriteGuard = core.WriteGuard

func New(host core.Host, guard WriteGuard) *Tool {
	return &Tool{host: host, guard: guard}
}

var _ agentlooptools.Tool = (*Tool)(nil)
