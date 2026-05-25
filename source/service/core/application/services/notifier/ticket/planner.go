package ticket

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"

	"naokiagents/service/core/domain/outbound"
	domainticket "naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Planner implements output.OutboundScopePlanner for ScopeTicket.
type Planner struct {
	tickets    output.TicketRepository
	appBaseURL string
}

func NewPlanner(tickets output.TicketRepository, appBaseURL string) *Planner {
	return &Planner{tickets: tickets, appBaseURL: appBaseURL}
}

func (p *Planner) Plan(ctx context.Context, scope outbound.Scope) (output.OutboundPlan, error) {
	if scope.Kind != outbound.ScopeTicket {
		return output.OutboundPlan{Stale: true}, nil
	}
	t, err := p.tickets.GetByID(ctx, scope.Value)
	if err != nil {
		return output.OutboundPlan{}, fmt.Errorf("ticket planner: get ticket: %w", err)
	}
	if t == nil {
		return output.OutboundPlan{Stale: true}, nil
	}
	var ag domainticket.Agentic
	if t.Agentic != nil {
		ag = *t.Agentic
	}
	tpl, ok := Trigger(t.Status, ag)
	if !ok {
		return output.OutboundPlan{Stale: true}, nil
	}
	return output.OutboundPlan{
		Template: tpl,
		Payload: outbound.Payload{
			"status":    string(t.Status),
			"substatus": t.Substatus,
			"agentic":   string(ag),
			"url":       p.ticketURL(scope.Value),
		},
	}, nil
}

func (p *Planner) ticketURL(ticketID string) string {
	if p.appBaseURL == "" {
		return ""
	}
	base, err := url.Parse(strings.TrimRight(p.appBaseURL, "/"))
	if err != nil {
		return ""
	}
	base.Path = path.Join(base.Path, "tickets", ticketID)
	return base.String()
}
