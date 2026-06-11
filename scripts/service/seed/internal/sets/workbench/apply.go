package workbench

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/supabaseauth"
	"naokiagents/scripts/service-seed/internal/wiring"
)

func ensureOrgAgent(ctx context.Context, deps *wiring.Deps, orgID string) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO org_agents (id, organization_id, name, description, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, 'ACTIVE', now(), now())
		 ON CONFLICT (id) DO NOTHING`,
		FullstackAgentID, orgID, FullstackAgentName,
		"Default fullstack coding agent. Workbench tenants assign workable tickets to it.",
	)
	if err != nil {
		return fmt.Errorf("insert org agent: %w", err)
	}
	return nil
}

// applyTenant scaffolds a tenant (account, organization) and then applies
// each of its projects (project + tracker + tickets + relations + directives
// + repo links). The user identity is upserted once per tenant.
func applyTenant(ctx context.Context, deps *wiring.Deps, t Tenant) error {
	accountID, err := ensureAccount(ctx, deps, t.Email)
	if err != nil {
		return fmt.Errorf("account: %w", err)
	}
	orgID, err := ensureOrganization(ctx, deps, t.OrgName, accountID)
	if err != nil {
		return fmt.Errorf("organization: %w", err)
	}
	if err := ensureOrgAgent(ctx, deps, orgID); err != nil {
		return fmt.Errorf("org agent: %w", err)
	}
	if err := ensureUserIdentity(ctx, deps, accountID); err != nil {
		return fmt.Errorf("user identity: %w", err)
	}
	for _, p := range t.Projects {
		if err := applyProject(ctx, deps, accountID, orgID, t, p); err != nil {
			return fmt.Errorf("project %s: %w", p.Name, err)
		}
	}
	return nil
}

// applyProject is the per-project apply pass: project + per-project tracker
// + tickets (with labels) + relations + directives + repo links (with
// prune). Each project owns its own tracker, derived from the tenant's
// prefix.
func applyProject(ctx context.Context, deps *wiring.Deps, accountID, orgID string, t Tenant, p Project) error {
	projectID, err := ensureProject(ctx, deps, p.Name, orgID)
	if err != nil {
		return fmt.Errorf("project: %w", err)
	}

	trackerName, trackerAlias := projectTrackerNaming(t, p)
	trackerID, err := ensureTracker(ctx, deps, trackerName, trackerAlias, projectID)
	if err != nil {
		return fmt.Errorf("tracker: %w", err)
	}

	// Resolve ticket UUIDs first so cross-ticket relations (declared by
	// fixture-local Key) can be wired in a second pass.
	ids := make(map[string]string, len(p.Tickets))
	for _, tk := range p.Tickets {
		id, err := ensureTicket(ctx, deps, orgID, trackerID, accountID, tk)
		if err != nil {
			return fmt.Errorf("ticket %s: %w", tk.Name, err)
		}
		ids[tk.Key] = id
		for _, lbl := range tk.Labels {
			if err := ensureLabel(ctx, deps, id, lbl); err != nil {
				return fmt.Errorf("label %s on %s: %w", lbl, tk.Name, err)
			}
		}
	}
	for _, rel := range p.Relations {
		from, ok := ids[rel.FromKey]
		if !ok {
			return fmt.Errorf("relation %s -> %s: unknown from-key", rel.FromKey, rel.ToKey)
		}
		to, ok := ids[rel.ToKey]
		if !ok {
			return fmt.Errorf("relation %s -> %s: unknown to-key", rel.FromKey, rel.ToKey)
		}
		if err := ensureRelation(ctx, deps, from, to, rel.Type); err != nil {
			return fmt.Errorf("relation: %w", err)
		}
	}
	for _, d := range p.Directives {
		if err := ensureDirective(ctx, deps, orgID, projectID, d); err != nil {
			return fmt.Errorf("directive %s: %w", d.Name, err)
		}
	}
	if len(p.Repos) > 0 {
		installationID, err := lookupGitHubInstallation(ctx, deps)
		if err != nil {
			return fmt.Errorf("repo links: %w", err)
		}
		for _, r := range p.Repos {
			if err := ensureRepoLink(ctx, deps, projectID, installationID, accountID, r); err != nil {
				return fmt.Errorf("repo link %s: %w", r.FullName, err)
			}
		}
		if err := pruneRepoLinks(ctx, deps, projectID, installationID, p.Repos); err != nil {
			return fmt.Errorf("prune repo links: %w", err)
		}
	}
	return nil
}

// ensureUserIdentity upserts the pinned GitHub OAuth identity onto a city
// tenant's account so flows that need a user-OAuth token (PR ops as the
// user) can run as the seeded users. All city tenants share the same token
// — workbench convenience, not a production pattern. token_expires_at is
// left NULL so the row never appears stale to the seeder; GitHub will reject
// the token server-side if it has actually rotated.
func ensureUserIdentity(ctx context.Context, deps *wiring.Deps, accountID string) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO vcs_identities
		    (account_id, provider, account_rid, login, access_token, scopes, token_expires_at, created_at, updated_at)
		 VALUES ($1, 'GITHUB', $2, $3, $4, $5, NULL, now(), now())
		 ON CONFLICT (account_id, provider) DO UPDATE SET
		    account_rid = EXCLUDED.account_rid,
		    login = EXCLUDED.login,
		    access_token = EXCLUDED.access_token,
		    scopes = EXCLUDED.scopes,
		    token_expires_at = NULL,
		    updated_at = now()`,
		accountID, workbenchUserAccountRID, workbenchUserLogin, workbenchUserToken, workbenchUserScopes,
	)
	if err != nil {
		return fmt.Errorf("upsert user identity: %w", err)
	}
	return nil
}

// ensureGitHubInstallation upserts the pinned rosvelthq sandbox installation
// row. Idempotent on (provider, installation_rid). Called once from Seed()
// before tenants are applied; lookupGitHubInstallation then resolves it.
func ensureGitHubInstallation(ctx context.Context, deps *wiring.Deps) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO vcs_installations
		    (provider, installation_rid, account_rid, account_login, account_type, status, created_at, updated_at)
		 VALUES ('GITHUB', $1, $2, $3, 'Organization', 'active', now(), now())
		 ON CONFLICT (provider, installation_rid) DO UPDATE SET
		    account_rid = EXCLUDED.account_rid,
		    account_login = EXCLUDED.account_login,
		    account_type = EXCLUDED.account_type,
		    status = EXCLUDED.status,
		    updated_at = now()`,
		rosvelthqInstallationRID, rosvelthqAccountRID, rosvelthqAccountLogin,
	)
	if err != nil {
		return fmt.Errorf("upsert vcs_installations: %w", err)
	}
	return nil
}

// lookupGitHubInstallation returns the id of the rosvelthq sandbox
// installation. ensureGitHubInstallation must have run first (Seed() calls
// it before applying tenants).
func lookupGitHubInstallation(ctx context.Context, deps *wiring.Deps) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM vcs_installations
		 WHERE provider = 'GITHUB' AND installation_rid = $1`,
		rosvelthqInstallationRID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("rosvelthq GITHUB installation not found — ensureGitHubInstallation should have run first")
	}
	if err != nil {
		return "", fmt.Errorf("select installation: %w", err)
	}
	return id, nil
}

// ensureRepoLink upserts the (vcs_repositories, vcs_repository_links) pair
// for one fixture repo. Identity (full_name) lives on vcs_repositories;
// default_branch is per-link.
func ensureRepoLink(ctx context.Context, deps *wiring.Deps, projectID, installationID, createdByUserID string, r Repo) error {
	branch := r.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	var repoID string
	err := deps.DB.QueryRowContext(ctx,
		`INSERT INTO vcs_repositories
		    (installation_id, repository_rid, full_name, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())
		 ON CONFLICT (installation_id, repository_rid) DO UPDATE SET
		    full_name  = EXCLUDED.full_name,
		    updated_at = now()
		 RETURNING id`,
		installationID, r.RepositoryRID, r.FullName,
	).Scan(&repoID)
	if err != nil {
		return fmt.Errorf("upsert vcs_repositories: %w", err)
	}
	_, err = deps.DB.ExecContext(ctx,
		`INSERT INTO vcs_links
		    (project_id, repository_id, default_branch, created_by_user_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now())
		 ON CONFLICT (project_id, repository_id) DO UPDATE SET
		    default_branch = EXCLUDED.default_branch,
		    updated_at     = now()`,
		projectID, repoID, branch, createdByUserID,
	)
	if err != nil {
		return fmt.Errorf("upsert vcs_repository_links: %w", err)
	}
	return nil
}

func ensureAccount(ctx context.Context, deps *wiring.Deps, email string) (string, error) {
	user, err := deps.Auth.Signup(ctx, email, email)
	if err != nil {
		if !errors.Is(err, supabaseauth.ErrUserAlreadyRegistered) {
			return "", fmt.Errorf("signup %s: %w", email, err)
		}
		user, err = deps.Auth.Login(ctx, email, email)
		if err != nil {
			return "", fmt.Errorf("login %s: %w", email, err)
		}
	}
	if _, err := deps.DB.ExecContext(ctx,
		`INSERT INTO idn_accounts (id, rid, name, created_at, updated_at)
		 VALUES ($1, $1, $2, now(), now())
		 ON CONFLICT (id) DO NOTHING`,
		user.ID, email,
	); err != nil {
		return "", fmt.Errorf("insert account: %w", err)
	}
	return user.ID, nil
}

func ensureOrganization(ctx context.Context, deps *wiring.Deps, name, adminID string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM org_organizations WHERE name = $1 LIMIT 1`, name,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = deps.DB.QueryRowContext(ctx,
			`INSERT INTO org_organizations (name, namespace, creator_account_id, created_at, updated_at)
			 VALUES ($1, $2, $3, now(), now())
			 RETURNING id`, name, "workbench-"+adminID, adminID,
		).Scan(&id)
	}
	if err != nil {
		return "", fmt.Errorf("organization %s: %w", name, err)
	}
	if _, err := deps.DB.ExecContext(ctx,
		`INSERT INTO org_members (account_id, organization_id, is_organization_owner, created_at)
		 VALUES ($1, $2, true, now())
		 ON CONFLICT (account_id, organization_id) DO NOTHING`,
		adminID, id,
	); err != nil {
		return "", fmt.Errorf("account_organizations: %w", err)
	}
	return id, nil
}

// ensureProject — projects.name is UNIQUE, so a plain SELECT-by-name is safe.
func ensureProject(ctx context.Context, deps *wiring.Deps, name, orgID string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM prj_projects WHERE name = $1`, name,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("select project: %w", err)
	}
	err = deps.DB.QueryRowContext(ctx,
		`INSERT INTO prj_projects (name, description, organization_id, created_at, updated_at)
		 VALUES ($1, '', $2, now(), now())
		 RETURNING id`, name, orgID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert project: %w", err)
	}
	return id, nil
}

// ensureTracker uses (project_id, alias) as the natural key (matches the
// schema-level UNIQUE constraint).
func ensureTracker(ctx context.Context, deps *wiring.Deps, name, alias, projectID string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM tkt_trackers WHERE project_id = $1 AND alias = $2`,
		projectID, alias,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("select tracker: %w", err)
	}
	err = deps.DB.QueryRowContext(ctx,
		`INSERT INTO tkt_trackers (project_id, name, alias, integration, created_at, updated_at)
		 VALUES ($1, $2, $3, 'INTERNAL', now(), now())
		 RETURNING id`, projectID, name, alias,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert tracker: %w", err)
	}
	return id, nil
}

// projectTrackerNaming derives a per-project tracker (name, alias) from the
// tenant's prefix. Name reads `<TenantTrackerName> — <ProjectName>`; alias
// is `<TenantAlias>-<projectSlug>`.
func projectTrackerNaming(t Tenant, p Project) (name, alias string) {
	name = t.TrackerName + " — " + p.Name
	alias = t.TrackerAlias + "-" + slugify(p.Name)
	return name, alias
}

func slugify(s string) string {
	out := make([]byte, 0, len(s))
	prevDash := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			out = append(out, c+('a'-'A'))
			prevDash = false
		case (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9'):
			out = append(out, c)
			prevDash = false
		default:
			if !prevDash && len(out) > 0 {
				out = append(out, '-')
				prevDash = true
			}
		}
	}
	for len(out) > 0 && out[len(out)-1] == '-' {
		out = out[:len(out)-1]
	}
	return string(out)
}

// ensureTicket treats (tracker_id, name) as the natural key. Re-running
// refreshes status/agent/complexity/confidence so a partial run can't leave
// drift behind.
func ensureTicket(ctx context.Context, deps *wiring.Deps, orgID, trackerID, creatorID string, t Ticket) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM tkt_tickets WHERE ticket_tracker_id = $1 AND name = $2 LIMIT 1`,
		trackerID, t.Name,
	).Scan(&id)
	switch {
	case err == nil:
		_, err := deps.DB.ExecContext(ctx,
			`UPDATE tkt_tickets
			 SET status = $2, substatus = $3, description = $4, priority = $5,
			     complexity = $6, confidence = $7, updated_at = now()
			 WHERE id = $1`,
			id, t.Status, t.Substatus, t.Description, t.Priority,
			nullableText(t.Complexity), nullableInt(t.Confidence),
		)
		if err != nil {
			return "", fmt.Errorf("refresh ticket: %w", err)
		}
		if err := ensureTicketAgentAssignment(ctx, deps, orgID, id, t.AssignedAgentID); err != nil {
			return "", err
		}
		return id, nil
	case errors.Is(err, sql.ErrNoRows):
	default:
		return "", fmt.Errorf("select ticket: %w", err)
	}
	err = deps.DB.QueryRowContext(ctx,
		`INSERT INTO tkt_tickets (
		    ticket_tracker_id, status, substatus, name, description, priority,
		    creator_account_id, complexity, confidence, created_at, updated_at
		 ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now(), now())
		 RETURNING id`,
		trackerID, t.Status, t.Substatus, t.Name, t.Description, t.Priority,
		creatorID, nullableText(t.Complexity), nullableInt(t.Confidence),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket: %w", err)
	}
	if err := ensureTicketAgentAssignment(ctx, deps, orgID, id, t.AssignedAgentID); err != nil {
		return "", err
	}
	return id, nil
}

func ensureTicketAgentAssignment(ctx context.Context, deps *wiring.Deps, orgID, ticketID, agentID string) error {
	if agentID == "" {
		_, err := deps.DB.ExecContext(ctx, `DELETE FROM tkt_ticket_agents WHERE ticket_id = $1`, ticketID)
		return err
	}
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO tkt_ticket_agents (organization_id, ticket_id, agent_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (ticket_id) DO UPDATE SET agent_id = EXCLUDED.agent_id`,
		orgID, ticketID, agentID,
	)
	if err != nil {
		return fmt.Errorf("set ticket agent: %w", err)
	}
	return nil
}

func ensureLabel(ctx context.Context, deps *wiring.Deps, ticketID, label string) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO tkt_labels (ticket_id, label, created_at)
		 VALUES ($1, $2, now())
		 ON CONFLICT (ticket_id, label) DO NOTHING`,
		ticketID, label,
	)
	return err
}

// ensureRelation — ticket_relations has no natural-key UNIQUE constraint, so
// guard with a SELECT on (from, to, type).
func ensureRelation(ctx context.Context, deps *wiring.Deps, fromID, toID, relType string) error {
	var existing string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM tkt_relations
		 WHERE from_ticket_id = $1 AND to_ticket_id = $2 AND type = $3
		 LIMIT 1`,
		fromID, toID, relType,
	).Scan(&existing)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("select relation: %w", err)
	}
	if _, err := deps.DB.ExecContext(ctx,
		`INSERT INTO tkt_relations (from_ticket_id, to_ticket_id, type, created_at)
		 VALUES ($1, $2, $3, now())`,
		fromID, toID, relType,
	); err != nil {
		return fmt.Errorf("insert relation: %w", err)
	}
	return nil
}

// ensureDirective — natural key is (organization_id, name). rel.projects scopes to project.
func ensureDirective(ctx context.Context, deps *wiring.Deps, orgID, projectID string, d Directive) error {
	relProjects := fmt.Sprintf(`["%s"]`, projectID)
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM org_directives WHERE organization_id = $1 AND name = $2`,
		orgID, d.Name,
	).Scan(&id)
	switch {
	case err == nil:
		_, err := deps.DB.ExecContext(ctx,
			`UPDATE org_directives
			 SET kind = $2, description = $3, content = $4, rel_projects = $5::jsonb, updated_at = now()
			 WHERE id = $1`,
			id, d.Kind, d.Description, d.Content, relProjects,
		)
		return err
	case errors.Is(err, sql.ErrNoRows):
	default:
		return fmt.Errorf("select directive: %w", err)
	}
	_, err = deps.DB.ExecContext(ctx,
		`INSERT INTO org_directives (
			organization_id, kind, name, description, content,
			rel_agents, rel_projects, rel_repositories, rel_globs, rel_job_kinds,
			created_at, updated_at
		 ) VALUES ($1, $2, $3, $4, $5, '[]'::jsonb, $6::jsonb, '[]'::jsonb, '[]'::jsonb, '[]'::jsonb, now(), now())`,
		orgID, d.Kind, d.Name, d.Description, d.Content, relProjects,
	)
	return err
}

// pruneRepoLinks deletes vcs_repository_links rows for this project +
// installation that are not in the fixture's Repos list. This keeps the seed
// authoritative across re-runs: if a repo is moved from one tenant to
// another, the previous tenant's row is removed instead of leaving a stale
// cross-tenant link behind.
func pruneRepoLinks(ctx context.Context, deps *wiring.Deps, projectID, installationID string, keep []Repo) error {
	rids := make([]int64, 0, len(keep))
	for _, r := range keep {
		rids = append(rids, r.RepositoryRID)
	}
	_, err := deps.DB.ExecContext(ctx,
		`DELETE FROM vcs_links l
		 USING vcs_repositories r
		 WHERE l.repository_id = r.id
		   AND l.project_id = $1
		   AND r.installation_id = $2
		   AND NOT (r.repository_rid = ANY($3::bigint[]))`,
		projectID, installationID, rids,
	)
	if err != nil {
		return fmt.Errorf("delete stale repo links: %w", err)
	}
	return nil
}

func nullableUUID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableInt(v int) any {
	if v <= 0 {
		return nil
	}
	return v
}
