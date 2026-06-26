package ticketcontext

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
)

const (
	defaultListLimit = 20
	maxListLimit     = 50
	maxOrgProjects   = 10
	maxDescChars     = 200
)

// DefaultActiveListStatuses are ticket statuses included when list filters omit status.
// Terminal/integration-complete tickets (DONE, DELIVERED, CANCELLED) require naoki_get_ticket.
func DefaultActiveListStatuses() []ticket.Status {
	return []ticket.Status{
		ticket.StatusBacklog,
		ticket.StatusToDo,
		ticket.StatusInProgress,
		ticket.StatusInReview,
		ticket.StatusBlocked,
	}
}

// ListTicketsScope selects project-local vs org-wide listing.
type ListTicketsScope string

const (
	ListScopeProject      ListTicketsScope = "project"
	ListScopeOrganization ListTicketsScope = "organization"
)

// ListTicketsInput filters list results.
type ListTicketsInput struct {
	Scope  ListTicketsScope
	Status []ticket.Status
	Query  string
	Limit  int
}

// ListTickets returns compact ticket rows within scope.
func ListTickets(ctx context.Context, r Repos, scope JobScope, in ListTicketsInput) ([]ListTicketRow, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	listScope := in.Scope
	if listScope == "" {
		if scope.ProjectID == "" {
			listScope = ListScopeOrganization
		} else {
			listScope = ListScopeProject
		}
	}

	var projectIDs []string
	switch listScope {
	case ListScopeProject:
		if scope.ProjectID == "" {
			return nil, fmt.Errorf("list tickets project scope: project_id required")
		}
		projectIDs = []string{scope.ProjectID}
	case ListScopeOrganization:
		if r.Projects == nil {
			return nil, fmt.Errorf("list tickets: project repository required for organization scope")
		}
		summaries, _, err := r.Projects.List(ctx, scope.OrganizationID, 0, maxOrgProjects)
		if err != nil {
			return nil, fmt.Errorf("list projects: %w", err)
		}
		projectIDs = projectIDsFromSummaries(summaries)
	default:
		if scope.ProjectID == "" {
			return nil, fmt.Errorf("list tickets project scope: project_id required")
		}
		projectIDs = []string{scope.ProjectID}
	}

	query := strings.ToLower(strings.TrimSpace(in.Query))
	var out []ListTicketRow
	for _, pid := range projectIDs {
		if len(out) >= limit {
			break
		}
		statuses := in.Status
		if len(statuses) == 0 {
			statuses = DefaultActiveListStatuses()
		}
		tickets, err := r.Tickets.ListByProjectAndStatuses(ctx, pid, statuses)
		if err != nil {
			return nil, fmt.Errorf("list tickets project %s: %w", pid, err)
		}
		for _, tk := range tickets {
			if len(out) >= limit {
				break
			}
			if query != "" && !matchesQuery(tk, query) {
				continue
			}
			out = append(out, ListTicketRow{
				ID:          tk.ID,
				Name:        tk.Name,
				Status:      tk.Status,
				ProjectID:   pid,
				Description: truncateDesc(tk.Description),
			})
		}
	}
	return out, nil
}

func projectIDsFromSummaries(summaries []project.Summary) []string {
	ids := make([]string, 0, len(summaries))
	for _, s := range summaries {
		ids = append(ids, s.ID)
	}
	return ids
}

func matchesQuery(tk ticket.Ticket, query string) bool {
	hay := strings.ToLower(tk.Name + " " + tk.Description)
	return strings.Contains(hay, query)
}

func truncateDesc(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxDescChars {
		return s
	}
	return s[:maxDescChars] + "…"
}
