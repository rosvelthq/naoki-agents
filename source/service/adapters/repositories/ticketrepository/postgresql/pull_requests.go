package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TicketPullRequestRepository = (*PullRequestRepository)(nil)

// PullRequestRepository persists ticket pull requests in tkt_ticket_pull_requests.
type PullRequestRepository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewPullRequestRepository(pg *postgresql.Client, org input.CurrentOrganization) *PullRequestRepository {
	return &PullRequestRepository{pg: pg, org: org}
}

func (r *PullRequestRepository) Save(ctx context.Context, pr ticket.PullRequest) error {
	state := pr.State
	if state == "" {
		state = ticket.PullRequestOpen
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO tkt_ticket_pull_requests
		     (organization_id, ticket_id, installation_id, repo_full_name, pr_number, url, state)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (organization_id, ticket_id, repo_full_name, pr_number)
		 DO UPDATE SET installation_id = EXCLUDED.installation_id,
		               url             = EXCLUDED.url,
		               state           = EXCLUDED.state,
		               updated_at      = now()`,
		r.org.ID(), pr.TicketID, pr.InstallationID, pr.RepoFullName, pr.PRNumber, pr.URL, string(state),
	)
	if err != nil {
		return fmt.Errorf("save ticket pull request: %w", err)
	}
	return nil
}

func (r *PullRequestRepository) ListByTicketID(ctx context.Context, ticketID string) ([]ticket.PullRequest, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, ticket_id, installation_id, repo_full_name, pr_number, url, state, created_at, updated_at
		 FROM tkt_ticket_pull_requests
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY created_at ASC`,
		r.org.ID(), ticketID,
	)
	if err != nil {
		return nil, fmt.Errorf("query ticket pull requests: %w", err)
	}
	defer rows.Close()

	var prs []ticket.PullRequest
	for rows.Next() {
		var pr ticket.PullRequest
		var state string
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&pr.ID, &pr.OrganizationID, &pr.TicketID, &pr.InstallationID,
			&pr.RepoFullName, &pr.PRNumber, &pr.URL, &state, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan ticket pull request: %w", err)
		}
		pr.State = ticket.PullRequestState(state)
		pr.CreatedAt = createdAt
		pr.UpdatedAt = updatedAt
		prs = append(prs, pr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ticket pull requests: %w", err)
	}
	return prs, nil
}

func (r *PullRequestRepository) SetState(ctx context.Context, ticketID, repoFullName string, prNumber int, state ticket.PullRequestState) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tkt_ticket_pull_requests
		 SET state = $1, updated_at = now()
		 WHERE organization_id = $2 AND ticket_id = $3 AND repo_full_name = $4 AND pr_number = $5`,
		string(state), r.org.ID(), ticketID, repoFullName, prNumber,
	)
	if err != nil {
		return fmt.Errorf("set ticket pull request state: %w", err)
	}
	return nil
}
