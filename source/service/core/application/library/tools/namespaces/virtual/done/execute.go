package done

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, t.run)
}

func (t *Tool) run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	if t.gate != nil {
		if allowed, reason := t.gate(ctx); !allowed {
			// Not an abort. The agent can still satisfy the precondition and call
			// done again; ending the run here would fail work that is one tool
			// call away from being correct.
			return core.Feedback("done is blocked: %s", reason)
		}
	}
	return Run(ctx, env, raw)
}

func Run(_ context.Context, _ unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Summary string `json:"summary"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	return core.Result{
		Content: a.Summary,
		Abort:   true,
		Stop:    ticketexecution.StoppedReasonDone,
	}, nil
}
