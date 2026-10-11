package httprequest

import (
	agentlooptools "naokiagents/services/agentruntime/tools"
	"naokiagents/services/agentruntime/tools/core"
)

type Tool struct {
	host core.Host
}

func New(host core.Host) *Tool {
	return &Tool{host: host}
}

var _ agentlooptools.Tool = (*Tool)(nil)
