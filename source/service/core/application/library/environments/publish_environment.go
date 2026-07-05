package environments

import (
	"context"
	"log"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
)

// PublishEnvironmentChanged emits ENVIRONMENT_CHANGED on ticket:{ticketId}.
func PublishEnvironmentChanged(
	ctx context.Context,
	broadcast interfaces.BroadcastService,
	ticketID, environmentID, status, lastError string,
) {
	if broadcast == nil || ticketID == "" || environmentID == "" {
		return
	}
	summary := ""
	if lastError != "" {
		summary = UserErrorSummary(lastError)
	}
	if err := broadcast.Publish(ctx, broadcastutil.EnvironmentChanged{
		TicketID:      ticketID,
		EnvironmentID: environmentID,
		Status:        status,
		LastError:     lastError,
		ErrorSummary:  summary,
	}); err != nil {
		log.Printf("environment broadcast: ENVIRONMENT_CHANGED %s: %v", environmentID, err)
	}
}
