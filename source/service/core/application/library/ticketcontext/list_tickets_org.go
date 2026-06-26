package ticketcontext

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

const orgProjectPageSize = 50

// ListTicketsInOrgInput filters assistant org-wide ticket listing (no job scope enum).
type ListTicketsInOrgInput struct {
	ProjectID string
	Status    []ticket.Status
	Query     string
	Limit     int
}

// ListTicketsInOrg lists tickets within an organization. Optional ProjectID limits to one project.
func ListTicketsInOrg(ctx context.Context, r Repos, organizationID string, in ListTicketsInOrgInput) ([]ListTicketRow, error) {
	if organizationID == "" {
		return nil, ErrOrganizationIDRequired
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}

	projectIDs, err := resolveOrgListProjectIDs(ctx, r, organizationID, in.ProjectID)
	if err != nil {
		return nil, err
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

func resolveOrgListProjectIDs(ctx context.Context, r Repos, organizationID, projectID string) ([]string, error) {
	if strings.TrimSpace(projectID) != "" {
		if r.Projects == nil {
			return nil, fmt.Errorf("list tickets: project repository required")
		}
		orgID, err := r.Projects.GetOrgIDByProjectID(ctx, projectID)
		if err != nil {
			return nil, fmt.Errorf("list tickets project: %w", err)
		}
		if orgID != organizationID {
			return nil, fmt.Errorf("list tickets: project not found in organization")
		}
		return []string{projectID}, nil
	}
	if r.Projects == nil {
		return nil, fmt.Errorf("list tickets: project repository required for organization listing")
	}
	var ids []string
	for offset := 0; ; offset += orgProjectPageSize {
		summaries, total, err := r.Projects.List(ctx, organizationID, offset, orgProjectPageSize)
		if err != nil {
			return nil, fmt.Errorf("list projects: %w", err)
		}
		ids = append(ids, projectIDsFromSummaries(summaries)...)
		if offset+len(summaries) >= total || len(summaries) == 0 {
			break
		}
	}
	return ids, nil
}
