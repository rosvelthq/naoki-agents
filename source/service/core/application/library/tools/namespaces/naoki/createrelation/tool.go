package createrelation

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
)

type Tool struct {
	host naokihost.EvalHost
}

func New(host naokihost.EvalHost) *Tool { return &Tool{host: host} }

var _ agentlooptools.Tool = (*Tool)(nil)
