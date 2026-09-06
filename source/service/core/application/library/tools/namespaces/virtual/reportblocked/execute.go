package reportblocked

import (
	"context"
	"encoding/json"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

func (*Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, Run)
}

func Run(_ context.Context, _ pod.Pod, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Reason string `json:"reason"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	return core.Result{
		Content: a.Reason,
		Abort:   true,
		Stop:    ticketexecution.StoppedReasonBlockedExternal,
	}, nil
}
