//go:build integration

package integration

import (
	"context"
	"database/sql"
	"testing"
)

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
