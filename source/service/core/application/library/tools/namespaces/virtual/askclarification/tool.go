package askclarification

import agentlooptools "naokiagents/service/core/application/library/tools"

type Tool struct{}

func New() *Tool { return &Tool{} }

var _ agentlooptools.Tool = (*Tool)(nil)
