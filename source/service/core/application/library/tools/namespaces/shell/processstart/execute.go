package processstart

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
	note := core.WaitForSetup(ctx, t.host)
	out, err := core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
	out.Content = core.WithSetupNote(out.Content, note)
	return out, err
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
		Name    string `json:"name"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	res, err := procmanager.Start(ctx, env, procmanager.StartOpts{
		Command: a.Command,
		Cwd:     a.Cwd,
		Name:    a.Name,
	})
	if err != nil {
		return core.Result{}, err
	}
	b, _ := json.Marshal(res)
	return core.Result{Content: string(b)}, nil
}
