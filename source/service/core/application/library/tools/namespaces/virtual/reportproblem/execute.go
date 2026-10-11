package reportproblem

import (
	"context"
	"encoding/json"
	"fmt"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime/tools/core"
	"naokiagents/services/agentruntime/tools/unit"
)

func (*Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, Run)
}

func Run(_ context.Context, _ unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Description string `json:"description"`
		Severity    string `json:"severity"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	msg := a.Description
	if a.Severity != "" {
		msg = fmt.Sprintf("[%s] %s", a.Severity, a.Description)
	}
	return core.Result{
		Content: msg,
		Abort:   true,
		Stop:    agentloopsvc.StopReason(ticketexecution.StoppedReasonCriticalProblem),
	}, nil
}
