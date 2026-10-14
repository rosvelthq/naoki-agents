package environments

import (
	"context"
	"log"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	domainenvironment "naokiagents/service/core/domain/environment"
)

// BootPhaseWriter persists the in-flight boot step for one environment.
type BootPhaseWriter interface {
	SetPhase(ctx context.Context, environmentID string, phase domainenvironment.Phase) error
}

// PublishEnvironmentChanged emits ENVIRONMENT_CHANGED on ticket:{ticketId}.
func PublishEnvironmentChanged(
	ctx context.Context,
	broadcast interfaces.BroadcastService,
	ticketID, environmentID, status, lastError string,
) {
	publishEnvironmentChanged(ctx, broadcast, broadcastutil.EnvironmentChanged{
		TicketID: ticketID, EnvironmentID: environmentID, Status: status,
		LastError: lastError, ErrorSummary: UserErrorSummary(lastError),
	})
}

// PublishEnvironmentAppChanged emits the application state separately from the
// infrastructure lifecycle carried by Status.
func PublishEnvironmentAppChanged(
	ctx context.Context,
	broadcast interfaces.BroadcastService,
	ticketID, environmentID, status string,
	appStatus domainenvironment.AppStatus,
	appError string,
) {
	publishEnvironmentChanged(ctx, broadcast, broadcastutil.EnvironmentChanged{
		TicketID: ticketID, EnvironmentID: environmentID, Status: status,
		AppStatus: string(appStatus), AppError: appError,
	})
}

func publishEnvironmentChanged(ctx context.Context, broadcast interfaces.BroadcastService, event broadcastutil.EnvironmentChanged) {
	ticketID, environmentID := event.TicketID, event.EnvironmentID
	if broadcast == nil || ticketID == "" || environmentID == "" {
		return
	}
	if err := broadcast.Publish(ctx, event); err != nil {
		log.Printf("environment broadcast: ENVIRONMENT_CHANGED %s: %v", environmentID, err)
	}
}

// ReportAppPhase records an in-place application boot/retry phase after the
// infrastructure is already RUNNING.
func ReportAppPhase(
	ctx context.Context,
	phases BootPhaseWriter,
	broadcast interfaces.BroadcastService,
	ticketID, environmentID string,
	phase domainenvironment.Phase,
) {
	if phases != nil {
		if err := phases.SetPhase(ctx, environmentID, phase); err != nil {
			log.Printf("environment app: set phase %q for %s: %v", phase, environmentID, err)
		}
	}
	PublishEnvironmentAppChanged(ctx, broadcast, ticketID, environmentID,
		string(domainenvironment.StatusRunning), domainenvironment.AppStatusStarting, "")
}

// ReportBootPhase records what the boot is doing now and notifies listeners.
// Persistence failures are logged and ignored so boot can continue.
func ReportBootPhase(
	ctx context.Context,
	phases BootPhaseWriter,
	broadcast interfaces.BroadcastService,
	ticketID, environmentID string,
	phase domainenvironment.Phase,
) {
	if phases != nil {
		if err := phases.SetPhase(ctx, environmentID, phase); err != nil {
			log.Printf("boot_environment: set phase %q for %s: %v", phase, environmentID, err)
		}
	}
	PublishEnvironmentChanged(ctx, broadcast, ticketID, environmentID, string(domainenvironment.StatusBooting), "")
}

// ClearBootPhase drops the in-flight boot step when boot finishes or fails.
func ClearBootPhase(ctx context.Context, phases BootPhaseWriter, environmentID string) {
	if phases == nil {
		return
	}
	// A failed boot often arrives with its context already cancelled; the
	// phase must still go, or the next boot would open on a stale step.
	if err := phases.SetPhase(context.WithoutCancel(ctx), environmentID, ""); err != nil {
		log.Printf("boot_environment: clear phase for %s: %v", environmentID, err)
	}
}
