package workspace

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	wsinternal "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	validateworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/validateworkspace"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// Re-exported for callers outside this tree, which cannot reach the internal
// package.
type (
	Deps         = wsinternal.Deps
	BuildFunc    = wsinternal.BuildFunc
	BuildOutcome = wsinternal.BuildOutcome
)

// Tools returns the NAOKIFILE tools for an agent working in a checkout. They
// read and test the workspace copy only: nothing here writes a shared draft.
func Tools(host core.Host, deps Deps) []agentloopsvc.Tool {
	if !deps.Configured() || host == nil {
		return nil
	}
	return []agentloopsvc.Tool{
		validateworkspace.New(host, deps),
		testworkspace.New(host, deps),
	}
}
