package assistantwrites

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
)

// resolveTracker maps a project id to its default tracker id. It returns a
// user-facing message (and empty id) when the project is missing or has no
// tracker, so the tool can surface guidance instead of failing the run.
func (s *service) resolveTracker(ctx context.Context, projectID string) (trackerID string, msg string, err error) {
	if projectID == "" {
		return "", fmt.Sprintf("%s: provide either `project_id` or `tracker_id`.", createTicketName), nil
	}
	trackers, _, err := s.deps.Trackers.ListByProject(ctx, projectID, 0, 1)
	if err != nil {
		return "", "", err
	}
	if len(trackers) == 0 {
		return "", fmt.Sprintf("No tracker found for project %s. The project may not exist or you may lack access.", projectID), nil
	}
	return trackers[0].ID, "", nil
}

// scopedTicketID resolves which ticket a session tool may write to. Omitting
// ticket_id means "my own ticket" — the common case, and the one the model has
// no id for. Any other id must resolve to the session's project; the
// organization boundary is already enforced by the scoped repositories, this
// adds the project boundary a session is confined to.
func (s *service) scopedTicketID(
	ctx context.Context,
	scope *interfaces.SessionToolScope,
	requested, toolName string,
) (ticketID string, msg string, err error) {
	requested = strings.TrimSpace(requested)
	if scope == nil {
		return requested, "", nil
	}
	if requested == "" || requested == scope.TicketID {
		if scope.TicketID == "" {
			return "", fmt.Sprintf("%s: this session has no ticket to act on.", toolName), nil
		}
		return scope.TicketID, "", nil
	}
	projectID, found, err := s.ticketProjectID(ctx, requested)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", fmt.Sprintf("Ticket %s was not found in this organization.", requested), nil
	}
	if scope.ProjectID == "" || projectID != scope.ProjectID {
		return "", fmt.Sprintf(
			"%s: ticket %s is outside this session's project. A session can only write to its own ticket (%s) and other tickets in project %s.",
			toolName, requested, scope.TicketID, scope.ProjectID,
		), nil
	}
	return requested, "", nil
}

// scopedTracker resolves the tracker a session may file a new ticket into: the
// requested one when it belongs to the session's project, otherwise the default
// tracker of that project. A session never files into another project.
func (s *service) scopedTracker(
	ctx context.Context,
	scope *interfaces.SessionToolScope,
	requestedTracker, requestedProject, toolName string,
) (trackerID string, msg string, err error) {
	if scope.ProjectID == "" {
		return "", fmt.Sprintf("%s: this session is not attached to a project.", toolName), nil
	}
	if p := strings.TrimSpace(requestedProject); p != "" && p != scope.ProjectID {
		return "", fmt.Sprintf(
			"%s: this session can only create tickets in its own project %s.", toolName, scope.ProjectID,
		), nil
	}
	if tr := strings.TrimSpace(requestedTracker); tr != "" {
		tracker, err := s.deps.Trackers.GetByID(ctx, tr)
		if err != nil {
			return "", "", fmt.Errorf("get tracker: %w", err)
		}
		if tracker == nil || tracker.ProjectID != scope.ProjectID {
			return "", fmt.Sprintf(
				"%s: tracker %s is not in this session's project %s.", toolName, tr, scope.ProjectID,
			), nil
		}
		return tracker.ID, "", nil
	}
	return s.resolveTracker(ctx, scope.ProjectID)
}

// ticketProjectID walks ticket → tracker → project. It reports found=false when
// either row is missing from the caller's organization.
func (s *service) ticketProjectID(ctx context.Context, ticketID string) (projectID string, found bool, err error) {
	if s.deps.Tickets == nil || s.deps.Trackers == nil {
		return "", false, nil
	}
	tk, err := s.deps.Tickets.GetByID(ctx, ticketID)
	if err != nil {
		return "", false, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return "", false, nil
	}
	tracker, err := s.deps.Trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return "", false, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", false, nil
	}
	return tracker.ProjectID, true, nil
}
