package giveup

import (
	"context"
	"encoding/json"

	"naokiagents/platform/llm"
	agentloopsvc "naokiagents/services/agentruntime"
	"naokiagents/services/agentruntime/tools/core"
	"naokiagents/services/agentruntime/tools/unit"
)

func (*Tool) Execute(ctx context.Context, call llm.ToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, Run)
}

func Run(_ context.Context, _ unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Reason string `json:"reason"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	return core.Result{
		Content: a.Reason,
		Abort:   true,
		Stop:    agentloopsvc.StopGaveUp,
	}, nil
}
