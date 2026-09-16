// Package ticketactionenqueue creates nk_action_runs + TICKET_ACTION_RUN after
// git merge (Naoki Actions / Automations).
package ticketactionenqueue

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	ticketactionrunenqueue "naokiagents/service/core/application/library/jobenqueue/ticketactionrun"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/ports/output"
)

// AfterMerge enqueues supabase_on_merge for a ticket that just landed merges.
// occurrenceKey must be stable per merge occurrence (e.g. merge:pr-12+34).
// If bindings is non-nil and the action is disabled for the project, returns ("", nil).
func AfterMerge(
	ctx context.Context,
	runs output.ActionRunRepository,
	bindings output.ActionBindingRepository,
	dispatch interfaces.JobDispatchService,
	organizationID, projectID, ticketID, occurrenceKey string,
) (jobID string, err error) {
	if runs == nil || dispatch == nil {
		return "", nil
	}
	organizationID = strings.TrimSpace(organizationID)
	projectID = strings.TrimSpace(projectID)
	ticketID = strings.TrimSpace(ticketID)
	occurrenceKey = strings.TrimSpace(occurrenceKey)
	if organizationID == "" || projectID == "" || ticketID == "" || occurrenceKey == "" {
		return "", fmt.Errorf("ticketactionenqueue: org, project, ticket, and occurrence are required")
	}

	kind := actionrun.ActionKindSupabaseOnMerge
	if enabled, err := actionEnabled(ctx, bindings, projectID, kind); err != nil {
		return "", err
	} else if !enabled {
		return "", nil
	}

	run, err := runs.GetByOccurrence(ctx, ticketID, kind, occurrenceKey)
	if err != nil {
		return "", fmt.Errorf("get action run: %w", err)
	}
	if run == nil {
		created, err := runs.Create(ctx, actionrun.Run{
			OrganizationID: organizationID,
			ProjectID:      projectID,
			TicketID:       ticketID,
			ActionKind:     kind,
			OccurrenceKey:  occurrenceKey,
			Status:         actionrun.StatusPending,
		})
		if err != nil {
			return "", fmt.Errorf("create action run: %w", err)
		}
		run = created
	}

	stored, err := dispatch.Enqueue(ctx, ticketactionrunenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: organizationID},
		TicketID:         ticketID,
		RunID:            run.ID,
		AttemptID:        occurrenceKey,
	})
	if err != nil {
		return "", fmt.Errorf("enqueue TICKET_ACTION_RUN: %w", err)
	}
	if len(stored) == 0 {
		return "", fmt.Errorf("enqueue TICKET_ACTION_RUN: empty result")
	}
	jobID = stored[0].ID
	run.JobID = jobID
	if err := runs.Update(ctx, *run); err != nil {
		return "", fmt.Errorf("link action run to job: %w", err)
	}
	return jobID, nil
}

func actionEnabled(
	ctx context.Context,
	bindings output.ActionBindingRepository,
	projectID string,
	kind actionrun.ActionKind,
) (bool, error) {
	def := true
	for _, e := range actionrun.Catalog() {
		if e.Kind == kind {
			def = e.DefaultEnabled
			break
		}
	}
	if bindings == nil {
		return def, nil
	}
	b, err := bindings.GetBinding(ctx, projectID, kind)
	if err != nil {
		return false, fmt.Errorf("get action binding: %w", err)
	}
	if b == nil {
		return def, nil
	}
	return b.Enabled, nil
}
