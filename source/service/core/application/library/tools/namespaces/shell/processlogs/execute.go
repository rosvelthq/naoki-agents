package processlogs

import (
	"context"
	"encoding/json"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/shell/internal/procmanager"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

type Tool struct {
	host core.Host
}

func New(host core.Host) *Tool { return &Tool{host: host} }

var _ agentlooptools.Tool = (*Tool)(nil)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		ID    string `json:"id"`
		Lines int    `json:"lines"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	res, err := procmanager.Logs(ctx, env, a.ID, a.Lines)
	if err != nil {
		return core.Result{}, err
	}
	b, _ := json.Marshal(res)
	return core.Result{Content: string(b)}, nil
}
