package websearch

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/ports/output"
)

type Tool struct {
	provider output.WebSearchProvider
}

func New(provider output.WebSearchProvider) *Tool {
	return &Tool{provider: provider}
}

var _ agentlooptools.Tool = (*Tool)(nil)
