//go:build integration

package integration

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/outbound"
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

// DefaultOrgAgentID returns the ACTIVE org agent provisioned at signup (Naoki Fullstack).
func DefaultOrgAgentID(t *testing.T, db *sql.DB, orgID string) string {
	t.Helper()
	var id string
	err := db.QueryRowContext(context.Background(),
		`SELECT id FROM org_agents
		 WHERE organization_id = $1 AND name = $2 AND status = 'ACTIVE'
		 ORDER BY created_at LIMIT 1`,
		orgID, agent.FullstackAgentName,
	).Scan(&id)
	if err != nil {
		t.Fatalf("default org agent for org %q: %v", orgID, err)
	}
	return id
}

// AddOrgMemberWithRole adds account to org with the named org role (e.g. "member").
func AddOrgMemberWithRole(t *testing.T, db *sql.DB, orgID, accountID, roleName string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO org_members (account_id, organization_id, is_organization_owner, role_id, status)
		 SELECT $1, $2, false, r.id, 'ACTIVE'
		 FROM org_roles r WHERE r.name = $3
		 ON CONFLICT (account_id, organization_id) DO UPDATE
		   SET role_id = EXCLUDED.role_id, is_organization_owner = false, status = 'ACTIVE'`,
		accountID, orgID, roleName,
	)
	if err != nil {
		t.Fatalf("add org member %q to %q as %q: %v", accountID, orgID, roleName, err)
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

// DirectiveIDByOrganizationKindName resolves an org directive primary key.
// SetTicketAIMetadata simulates AI / internal persistence of read-only ticket fields (not settable via public create/update JSON).
func SetTicketAIMetadata(t *testing.T, db *sql.DB, ticketID string, confidence int, effort string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`UPDATE tkt_tickets SET confidence = $1, effort = $2, updated_at = now() WHERE id = $3`,
		confidence, effort, ticketID,
	)
	if err != nil {
		t.Fatalf("set ticket AI metadata: %v", err)
	}
}

// OutboundJobCountForTicket counts orc_jobs rows for the ticket-scoped outbound
// idempotency key (one non-terminal row expected across multiple Move calls).
func OutboundJobCountForTicket(t *testing.T, db *sql.DB, orgID, ticketID string) int {
	t.Helper()
	idem := jobenqueue.OrgScopedKey(orgID, fmt.Sprintf("outbound:%s:%s", outbound.ScopeTicket, ticketID))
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

func DirectiveIDByOrganizationKindName(t *testing.T, db *sql.DB, organizationID, kind, name string) string {
	t.Helper()
	var id string
	err := db.QueryRowContext(context.Background(),
		`SELECT id FROM org_directives WHERE organization_id = $1 AND kind = $2 AND name = $3`,
		organizationID, kind, name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("directive id for org %q kind %q name %q: %v", organizationID, kind, name, err)
	}
	return id
}
