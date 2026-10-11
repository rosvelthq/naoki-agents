package processlist

import (
	"context"
	"encoding/json"

	"naokiagents/platform/llm"
	agentloopsvc "naokiagents/services/agentruntime"
	agentlooptools "naokiagents/services/agentruntime/tools"
	"naokiagents/services/agentruntime/tools/core"
	"naokiagents/services/agentruntime/tools/namespaces/shell/internal/procmanager"
	"naokiagents/services/agentruntime/tools/unit"
)

type Tool struct {
	host core.Host
}

func New(host core.Host) *Tool { return &Tool{host: host} }

var _ agentlooptools.Tool = (*Tool)(nil)

func (t *Tool) Execute(ctx context.Context, call llm.ToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	res, err := procmanager.List(ctx, env)
	if err != nil {
		return core.Result{}, err
	}
	b, _ := json.Marshal(res)
	return core.Result{Content: string(b)}, nil
}
