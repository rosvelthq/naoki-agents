package ticket

import (
	"context"
	"log/slog"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/domain/ticketevent"
)

type AuditRecorder struct {
	append interfaces.TicketEventAppendService
}

func NewAuditRecorder(append interfaces.TicketEventAppendService) *AuditRecorder {
	return &AuditRecorder{append: append}
}

func (r *AuditRecorder) Record(ctx context.Context, scope outbound.Scope, template outbound.Template, channel, status, note string) {
	if r.append == nil || scope.Kind != outbound.ScopeTicket {
		return
	}
	var evStatus ticketevent.Status
	switch status {
	case "succeeded":
		evStatus = ticketevent.StatusSucceeded
	case "failed":
		evStatus = ticketevent.StatusFailed
	default:
		evStatus = ticketevent.StatusInfo
	}
	if _, err := r.append.Append(ctx, OutboundPingAppendRequest{
		TicketID: scope.Value,
		Status:   evStatus,
		Template: template,
		Channel:  channel,
		Note:     note,
	}); err != nil {
		slog.WarnContext(ctx, "outbound audit append failed",
			"ticket_id", scope.Value,
			"template", template,
			"channel", channel,
			"err", err,
		)
	}
}
