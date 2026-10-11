package composition

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/environments/previewlimits"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// NewPreviewLimits builds the preview caps. app is read only when a sweep stops
// or notifies, by which time RegisterAll has filled it.
func NewPreviewLimits(
	enabled bool,
	bootDisabled string,
	entitlements interfaces.EntitlementsService,
	usage output.EnvironmentUsageRepository,
	app func() *App,
	logger output.Logger,
) interfaces.PreviewLimitsService {
	inOrg := func(orgID string, fn func(di.Resolver) error) error {
		scope := app().Container().NewScope()
		defer scope.Close()
		di.MustGet[input.ScopeContext](scope).SetOrganizationID(orgID)
		return fn(scope)
	}
	stop := func(ctx context.Context, orgID, environmentID string) error {
		return inOrg(orgID, func(r di.Resolver) error {
			_, err := di.MustGet[interfaces.EnvironmentLifecycleService](r).
				RequestTeardown(ctx, interfaces.EnvironmentTeardownRequest{EnvironmentID: environmentID})
			return err
		})
	}
	// The notice lands in the ticket's latest thread, like a failed agent turn.
	notify := func(ctx context.Context, orgID, ticketID, text string) error {
		return inOrg(orgID, func(r di.Resolver) error {
			tickets := di.MustGet[output.TicketRepository](r)
			threads, _, err := tickets.ListThreads(ctx, ticketID, 0, 1)
			if err != nil || len(threads) == 0 {
				return err
			}
			note := ticket.Message{ThreadID: threads[0].ID, Author: ticket.AuthorSystem,
				Kind: ticket.MessageKindProse, Message: text, Significance: ticket.SignificanceTurn}
			// Persisted only: the thread shows it on its next load, not live.
			_, _, err = tickets.CreateMessage(ctx, note)
			return err
		})
	}
	return previewlimits.NewService(enabled, bootDisabled, entitlements, usage, stop, notify, logger)
}
