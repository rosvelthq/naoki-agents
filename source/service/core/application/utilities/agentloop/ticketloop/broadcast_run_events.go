package ticketloop

import (
	"context"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
)

func BroadcastRunEvents(svc interfaces.BroadcastService, ticketIDs []string, jobID, jobKind string) agentloopsvc.RunEvents {
	if svc == nil || len(ticketIDs) == 0 {
		return agentloopsvc.RunEvents{}
	}
	publish := func(ctx context.Context, action, details string) {
		_ = svc.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: ticketIDs,
			JobID:     jobID,
			JobKind:   jobKind,
			Action:    action,
			Details:   details,
		})
	}
	return agentloopsvc.RunEvents{
		OnTurn: func(c context.Context, ev agentloopsvc.TurnEvent) {
			if ev.Err != nil {
				return
			}
			publish(c, broadcastutil.ActionAgentTurn, "")
		},
		OnToolCall: func(c context.Context, ev agentloopsvc.ToolCallEvent) {
			details := ev.Call.Name
			if ev.Tool != nil {
				details = ev.Tool.ToHumanString(ev.Call)
			}
			publish(c, "tool."+ev.Call.Name, details)
		},
		OnToolResult: func(c context.Context, ev agentloopsvc.ToolResultEvent) {
			details := ""
			if ev.Err != nil {
				details = truncateHuman(ev.Err.Error(), 120)
			} else {
				details = ev.Output.ToHumanString()
			}
			publish(c, "tool."+ev.Call.Name, details)
		},
	}
}

func truncateHuman(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	const ell = "…"
	if max <= len(ell) {
		return ell[:max]
	}
	return s[:max-len(ell)] + ell
}
