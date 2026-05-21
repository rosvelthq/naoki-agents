package webfetch

import (
	agentlooptools "naokiagents/service/core/application/utilities/tools"
	"naokiagents/service/core/ports/output"
)

type Tool struct {
	provider output.WebFetchProvider
}

func New(provider output.WebFetchProvider) *Tool {
	return &Tool{provider: provider}
}

var _ agentlooptools.Tool = (*Tool)(nil)
