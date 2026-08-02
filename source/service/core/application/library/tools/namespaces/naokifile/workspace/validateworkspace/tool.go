package validateworkspace

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
)

type Tool struct {
	host core.Host
	deps internal.Deps
}

func New(host core.Host, deps internal.Deps) *Tool {
	return &Tool{host: host, deps: deps}
}

var _ agentlooptools.Tool = (*Tool)(nil)
