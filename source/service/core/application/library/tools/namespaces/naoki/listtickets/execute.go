package listtickets

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, func(ctx context.Context, _ unit.Executor, raw json.RawMessage) (core.Result, error) {
		return Run(ctx, t.host, raw)
	})
}

func Run(ctx context.Context, host naokihost.Host, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Scope  string   `json:"scope"`
		Status []string `json:"status"`
		Query  string   `json:"query"`
		Limit  int      `json:"limit"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	limit := a.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	scope := ticketcontext.ListTicketsScope(a.Scope)
	statuses := make([]ticket.Status, 0, len(a.Status))
	for _, s := range a.Status {
		statuses = append(statuses, ticket.Status(s))
	}
	hostScope, err := ticketcontext.ScopeFromHost(host)
	if err != nil {
		return core.Result{}, err
	}
	rows, err := ticketcontext.ListTickets(ctx, host.Repos(), hostScope, ticketcontext.ListTicketsInput{
		Scope:  scope,
		Status: statuses,
		Query:  a.Query,
		Limit:  limit,
	})
	if err != nil {
		return core.Result{}, err
	}
	content := naokihost.TruncateOutput(ticketcontext.FormatListTickets(rows, hostScope))
	return core.Result{Content: content}, nil
}
