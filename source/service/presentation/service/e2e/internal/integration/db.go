//go:build integration

package integration

import (
	"context"
	"database/sql"
	"testing"
)

// EnsureAccountExists inserts a minimal idn_accounts row if missing.
func EnsureAccountExists(t *testing.T, db *sql.DB, accountID, name string) {
	t.Helper()
	if accountID == "" {
		t.Fatalf("ensure account exists: empty accountID")
	}
	if name == "" {
		name = accountID
	}
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO idn_accounts (id, rid, name, created_at, updated_at)
		 VALUES ($1, $1, $2, now(), now())
		 ON CONFLICT (id) DO NOTHING`,
		accountID, name,
	)
	if err != nil {
		t.Fatalf("ensure account exists %q: %v", accountID, err)
	}
}

// EnsureAgentExists inserts a minimal tkt_agents row if missing.
// Required before assigning agent.FullstackAgentID on a ticket (FK tkt_tickets_assigned_agent_id_fkey).
func EnsureAgentExists(t *testing.T, db *sql.DB, agentID, name string) {
	t.Helper()
	if agentID == "" {
		t.Fatalf("ensure agent exists: empty agentID")
	}
	if name == "" {
		name = agentID
	}
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO tkt_agents (id, name, created_at, updated_at)
		 VALUES ($1, $2, now(), now())
		 ON CONFLICT (id) DO NOTHING`,
		agentID, name,
	)
	if err != nil {
		t.Fatalf("ensure agent exists %q: %v", agentID, err)
	}
}

// OrganizationIDForAccount resolves the org where the account is administrator (signup path).
func OrganizationIDForAccount(t *testing.T, db *sql.DB, accountID string) (string, error) {
	t.Helper()
	var orgID string
	err := db.QueryRowContext(context.Background(),
		`SELECT id FROM org_organizations WHERE creator_account_id = $1 LIMIT 1`,
		accountID,
	).Scan(&orgID)
	if err != nil {
		return "", err
	}
	return orgID, nil
}

// ProjectIDByOrganizationAndName resolves a project id for E2E URLs when HTTP responses omit projectId.
func ProjectIDByOrganizationAndName(t *testing.T, db *sql.DB, orgID, name string) string {
	t.Helper()
	var id string
	err := db.QueryRowContext(context.Background(),
		`SELECT id FROM prj_projects WHERE organization_id = $1 AND name = $2`,
		orgID, name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("project id for org %q name %q: %v", orgID, name, err)
	}
	return id
}

// DirectiveIDByProjectKindName resolves a directive primary key for DELETE URLs.
// List and add handlers expose only kind, name, and content — not ids.
// SetTicketAIMetadata simulates AI / internal persistence of read-only ticket fields (not settable via public create/update JSON).
func SetTicketAIMetadata(t *testing.T, db *sql.DB, ticketID string, confidence int, complexity string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`UPDATE tkt_tickets SET confidence = $1, complexity = $2, updated_at = now() WHERE id = $3`,
		confidence, complexity, ticketID,
	)
	if err != nil {
		t.Fatalf("set ticket AI metadata: %v", err)
	}
}

// OutboundJobCountForTicket counts orc_jobs rows for the ticket-scoped outbound
// idempotency key (one non-terminal row expected across multiple Move calls).
func OutboundJobCountForTicket(t *testing.T, db *sql.DB, ticketID string) int {
	t.Helper()
	idem := "outbound:TICKET:" + ticketID
	var n int
	err := db.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM orc_jobs
		 WHERE idempotency = $1 AND kind = 'OUTBOUND_CHECK'
		   AND status IN ('QUEUED', 'RUNNING')`,
		idem,
	).Scan(&n)
	if err != nil {
		t.Fatalf("count outbound jobs for ticket %q: %v", ticketID, err)
	}
	return n
}

func DirectiveIDByProjectKindName(t *testing.T, db *sql.DB, projectID, kind, name string) string {
	t.Helper()
	var id string
	err := db.QueryRowContext(context.Background(),
		`SELECT id FROM wsp_directives WHERE project_id = $1 AND kind = $2 AND name = $3`,
		projectID, kind, name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("directive id for project %q kind %q name %q: %v", projectID, kind, name, err)
	}
	return id
}
