package listrelations

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
)

type Tool struct {
	host naokihost.Host
}

func New(host naokihost.Host) *Tool { return &Tool{host: host} }

var _ agentlooptools.Tool = (*Tool)(nil)
