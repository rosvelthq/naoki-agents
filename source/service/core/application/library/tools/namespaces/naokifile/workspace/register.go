package workspace

import (
	validateworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/validateworkspace"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	wsinternal "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// Deps is re-exported for callers outside this tree.
type Deps = wsinternal.Deps

// Tools returns ticket-execution NAOKIFILE tools. Does not mutate shared Lab head.
func Tools(host core.Host, deps Deps) []agentloopsvc.Tool {
	if !deps.Configured() || host == nil {
		return nil
	}
	return []agentloopsvc.Tool{
		validateworkspace.New(host, deps),
		testworkspace.New(host, deps),
	}
}
