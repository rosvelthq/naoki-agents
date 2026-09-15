package gitensuretool

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/internal/core"
)

// Tool exposes gitensure detect/update to session and execution agents (W3809).
type Tool struct {
	host core.Host
}

func New(host core.Host) *Tool {
	return &Tool{host: host}
}

var _ agentlooptools.Tool = (*Tool)(nil)
