package ticket

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

// AuditRecorder appends OUTBOUND_PING events for ticket scopes.
type AuditRecorder struct {
	events output.TicketEventRepository
}

func NewAuditRecorder(events output.TicketEventRepository) *AuditRecorder {
	return &AuditRecorder{events: events}
}

func (r *AuditRecorder) Record(ctx context.Context, scope outbound.Scope, template outbound.Template, channel, status, note string) {
	if r.events == nil || scope.Kind != outbound.ScopeTicket {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"template": string(template),
		"channel":  channel,
		"status":   status,
		"note":     note,
	})
	var evStatus ticketevent.Status
	switch status {
	case "succeeded":
		evStatus = ticketevent.StatusSucceeded
	case "failed":
		evStatus = ticketevent.StatusFailed
	default:
		evStatus = ticketevent.StatusInfo
	}
	_, _ = r.events.Append(ctx, ticketevent.Event{
		TicketID: scope.Value,
		Kind:     ticketevent.KindOutboundPing,
		Status:   evStatus,
		Payload:  payload,
	})
}
