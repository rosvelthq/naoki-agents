package updateplan

import agentlooptools "naokiagents/services/agentruntime/tools"

type Tool struct{}

func New() *Tool { return &Tool{} }

var _ agentlooptools.Tool = (*Tool)(nil)
