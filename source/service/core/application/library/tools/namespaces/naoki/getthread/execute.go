package getthread

import (
	"context"
	"encoding/json"
	"errors"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, func(ctx context.Context, _ output.Environment, raw json.RawMessage) (core.Result, error) {
		return Run(ctx, t.host, raw)
	})
}

func Run(ctx context.Context, host naokihost.Host, raw json.RawMessage) (core.Result, error) {
	var a struct {
		ThreadID      string `json:"thread_id"`
		MessageLimit  int    `json:"message_limit"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.ThreadID == "" {
		return core.Feedback("%s: missing required `thread_id` argument", Name)
	}
	detail, err := ticketcontext.GetThread(ctx, host.Repos(), host.Scope(), a.ThreadID, a.MessageLimit)
	if err != nil {
		if errors.Is(err, ticketcontext.ErrInaccessible) {
			return core.Result{Content: ticketcontext.InaccessibleMessage}, nil
		}
		return core.Result{}, err
	}
	_, projectID, err := ticketcontext.ResolveTicket(ctx, host.Repos(), host.Scope(), detail.Thread.TicketID)
	if err != nil {
		if errors.Is(err, ticketcontext.ErrInaccessible) {
			return core.Result{Content: ticketcontext.InaccessibleMessage}, nil
		}
		return core.Result{}, err
	}
	content := naokihost.TruncateOutput(ticketcontext.FormatThreadDetail(detail, host.Scope(), projectID))
	return core.Result{Content: content}, nil
}
