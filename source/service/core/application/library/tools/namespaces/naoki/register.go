package naoki

import (
	"naokiagents/service/core/application/library/tools/namespaces/naoki/createrelation"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/getticket"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/getthread"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/listactivity"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/listrelations"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/listtickets"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/listthreads"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// NaokiTools returns read-only ticket context tools for agent loops.
func NaokiTools(h naokihost.Host) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{
		getticket.New(h),
		listtickets.New(h),
		listthreads.New(h),
		getthread.New(h),
		listrelations.New(h),
		listactivity.New(h),
	}
}

// NaokiEvalTools returns read and write naoki tools for the evaluation agent loop.
func NaokiEvalTools(h naokihost.EvalHost) []agentloopsvc.Tool {
	tools := NaokiTools(h)
	tools = append(tools, createrelation.New(h))
	return tools
}
