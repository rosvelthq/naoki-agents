package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/domain/project"
	"naokiagents/core/ports/output"
)

var _ output.ProjectRegistry = (*Registry)(nil)

type Registry struct {
	db *sql.DB
}

func New(db *sql.DB) *Registry {
	return &Registry{db: db}
}

func (r *Registry) Create(ctx context.Context, p *project.Project) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create tx: %w", err)
	}
	defer tx.Rollback()

	pr := fromProject(p)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO projects (id, account_id, name, base_branch, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		pr.ID, pr.AccountID, pr.Name, pr.BaseBranch, pr.CreatedAt, pr.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert project: %w", err)
	}

	for _, repo := range p.Repositories {
		rr := fromRepository(repo, p.ID)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO repositories (id, project_id, local_path, remote, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			rr.ID, rr.ProjectID, rr.LocalPath, rr.Remote, rr.CreatedAt, rr.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert repository: %w", err)
		}
	}

	for _, tracker := range p.IssueTrackers {
		tr, err := fromIssueTracker(tracker, p.ID)
		if err != nil {
			return fmt.Errorf("map isstracker: %w", err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO isstrackers (id, project_id, adapter, dashboard_id, agent_assignee_value, processable_statuses, enabled, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tr.ID, tr.ProjectID, tr.Adapter, tr.DashboardID, tr.AgentAssigneeValue, tr.ProcessableStatuses, tr.Enabled, tr.CreatedAt, tr.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert isstracker: %w", err)
		}
	}

	return tx.Commit()
}

func (r *Registry) Get(ctx context.Context, id string) (*project.Project, error) {
	var pr projectRow
	err := r.db.QueryRowContext(ctx, `
		SELECT id, account_id, name, base_branch, created_at, updated_at
		FROM projects WHERE id = ?`, id,
	).Scan(&pr.ID, &pr.AccountID, &pr.Name, &pr.BaseBranch, &pr.CreatedAt, &pr.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}

	repos, err := r.loadRepositories(ctx, id)
	if err != nil {
		return nil, err
	}

	trackers, err := r.loadIssueTrackers(ctx, id)
	if err != nil {
		return nil, err
	}

	return toProject(pr, repos, trackers), nil
}

func (r *Registry) GetByName(ctx context.Context, name string) (*project.Project, error) {
	var pr projectRow
	err := r.db.QueryRowContext(ctx, `
		SELECT id, account_id, name, base_branch, created_at, updated_at
		FROM projects WHERE name = ?`, name,
	).Scan(&pr.ID, &pr.AccountID, &pr.Name, &pr.BaseBranch, &pr.CreatedAt, &pr.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get project by name: %w", err)
	}

	repos, err := r.loadRepositories(ctx, pr.ID)
	if err != nil {
		return nil, err
	}

	trackers, err := r.loadIssueTrackers(ctx, pr.ID)
	if err != nil {
		return nil, err
	}

	return toProject(pr, repos, trackers), nil
}

func (r *Registry) List(ctx context.Context) ([]*project.Project, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, account_id, name, base_branch, created_at, updated_at
		FROM projects ORDER BY name`,
	)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	// Collect all rows first before making nested queries (SQLite single-connection)
	var projectRows []projectRow
	for rows.Next() {
		var pr projectRow
		if err := rows.Scan(&pr.ID, &pr.AccountID, &pr.Name, &pr.BaseBranch, &pr.CreatedAt, &pr.UpdatedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan project: %w", err)
		}
		projectRows = append(projectRows, pr)
	}
	rows.Close()

	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Now load related data for each project
	var projects []*project.Project
	for _, pr := range projectRows {
		repos, err := r.loadRepositories(ctx, pr.ID)
		if err != nil {
			return nil, err
		}

		trackers, err := r.loadIssueTrackers(ctx, pr.ID)
		if err != nil {
			return nil, err
		}

		projects = append(projects, toProject(pr, repos, trackers))
	}

	return projects, nil
}

func (r *Registry) Update(ctx context.Context, p *project.Project) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update tx: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		UPDATE projects SET name = ?, base_branch = ?, account_id = ?, updated_at = datetime('now')
		WHERE id = ?`,
		p.Name, p.BaseBranch, p.AccountID, p.ID,
	)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	// Diff-based repository update: only delete removed, insert new, update existing.
	existingRepoIDs, err := r.existingIDs(ctx, tx, "repositories", p.ID)
	if err != nil {
		return fmt.Errorf("query existing repositories: %w", err)
	}
	wantRepoIDs := make(map[string]bool, len(p.Repositories))
	for _, repo := range p.Repositories {
		wantRepoIDs[repo.ID] = true
	}
	for id := range existingRepoIDs {
		if !wantRepoIDs[id] {
			_, err = tx.ExecContext(ctx, `DELETE FROM repositories WHERE id = ?`, id)
			if err != nil {
				return fmt.Errorf("delete repository %s: %w", id, err)
			}
		}
	}
	for _, repo := range p.Repositories {
		rr := fromRepository(repo, p.ID)
		if existingRepoIDs[rr.ID] {
			_, err = tx.ExecContext(ctx, `
				UPDATE repositories SET local_path = ?, remote = ?, updated_at = ?
				WHERE id = ?`,
				rr.LocalPath, rr.Remote, rr.UpdatedAt, rr.ID,
			)
		} else {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO repositories (id, project_id, local_path, remote, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`,
				rr.ID, rr.ProjectID, rr.LocalPath, rr.Remote, rr.CreatedAt, rr.UpdatedAt,
			)
		}
		if err != nil {
			return fmt.Errorf("upsert repository: %w", err)
		}
	}

	// Diff-based isstracker update: only delete removed, insert new, update existing.
	existingTrackerIDs, err := r.existingIDs(ctx, tx, "isstrackers", p.ID)
	if err != nil {
		return fmt.Errorf("query existing isstrackers: %w", err)
	}
	wantTrackerIDs := make(map[string]bool, len(p.IssueTrackers))
	for _, t := range p.IssueTrackers {
		wantTrackerIDs[t.ID] = true
	}
	// Delete removed trackers
	for id := range existingTrackerIDs {
		if !wantTrackerIDs[id] {
			_, err = tx.ExecContext(ctx, `DELETE FROM isstrackers WHERE id = ?`, id)
			if err != nil {
				return fmt.Errorf("delete isstracker %s: %w", id, err)
			}
		}
	}
	// Upsert current trackers
	for _, tracker := range p.IssueTrackers {
		tr, err := fromIssueTracker(tracker, p.ID)
		if err != nil {
			return fmt.Errorf("map isstracker: %w", err)
		}
		if existingTrackerIDs[tr.ID] {
			_, err = tx.ExecContext(ctx, `
				UPDATE isstrackers SET adapter = ?, dashboard_id = ?, agent_assignee_value = ?, processable_statuses = ?, enabled = ?, updated_at = ?
				WHERE id = ?`,
				tr.Adapter, tr.DashboardID, tr.AgentAssigneeValue, tr.ProcessableStatuses, tr.Enabled, tr.UpdatedAt, tr.ID,
			)
		} else {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO isstrackers (id, project_id, adapter, dashboard_id, agent_assignee_value, processable_statuses, enabled, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				tr.ID, tr.ProjectID, tr.Adapter, tr.DashboardID, tr.AgentAssigneeValue, tr.ProcessableStatuses, tr.Enabled, tr.CreatedAt, tr.UpdatedAt,
			)
		}
		if err != nil {
			return fmt.Errorf("upsert isstracker: %w", err)
		}
	}

	return tx.Commit()
}

func (r *Registry) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	return nil
}

func (r *Registry) Upsert(ctx context.Context, p *project.Project) error {
	existing, err := r.Get(ctx, p.ID)
	if err != nil {
		return fmt.Errorf("check existing project: %w", err)
	}

	if existing == nil {
		return r.Create(ctx, p)
	}
	return r.Update(ctx, p)
}

func (r *Registry) FindByIssueTracker(ctx context.Context, trackerType, dashboardID string) (*project.Project, error) {
	var projectID string
	err := r.db.QueryRowContext(ctx, `
		SELECT project_id FROM isstrackers WHERE adapter = ? AND dashboard_id = ?`,
		trackerType, dashboardID,
	).Scan(&projectID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find by isstracker: %w", err)
	}

	return r.Get(ctx, projectID)
}

func (r *Registry) loadRepositories(ctx context.Context, projectID string) ([]repositoryRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, project_id, local_path, remote, created_at, updated_at
		FROM repositories WHERE project_id = ?`, projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("load repositories: %w", err)
	}
	defer rows.Close()

	var repos []repositoryRow
	for rows.Next() {
		var rr repositoryRow
		if err := rows.Scan(&rr.ID, &rr.ProjectID, &rr.LocalPath, &rr.Remote, &rr.CreatedAt, &rr.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan repository: %w", err)
		}
		repos = append(repos, rr)
	}
	return repos, rows.Err()
}

func (r *Registry) loadIssueTrackers(ctx context.Context, projectID string) ([]isstrackerRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, project_id, adapter, dashboard_id, agent_assignee_value, processable_statuses, enabled, created_at, updated_at
		FROM isstrackers WHERE project_id = ?`, projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("load isstrackers: %w", err)
	}
	defer rows.Close()

	var trackers []isstrackerRow
	for rows.Next() {
		var tr isstrackerRow
		if err := rows.Scan(&tr.ID, &tr.ProjectID, &tr.Adapter, &tr.DashboardID, &tr.AgentAssigneeValue, &tr.ProcessableStatuses, &tr.Enabled, &tr.CreatedAt, &tr.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan isstracker: %w", err)
		}
		trackers = append(trackers, tr)
	}
	return trackers, rows.Err()
}

// existingIDs returns the set of IDs currently stored for a given table and project.
func (r *Registry) existingIDs(ctx context.Context, tx *sql.Tx, table, projectID string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM `+table+` WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

func (r *Registry) UpsertDirectives(ctx context.Context, projectID string, directives []project.Directive) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert directives tx: %w", err)
	}
	defer tx.Rollback()

	for _, d := range directives {
		dr := fromDirective(d, projectID)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO directives (id, project_id, kind, name, description, apply_rules, content, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (project_id, kind, name) DO UPDATE SET
				description = excluded.description,
				apply_rules = excluded.apply_rules,
				content = excluded.content,
				updated_at = excluded.updated_at`,
			dr.ID, dr.ProjectID, dr.Kind, dr.Name, dr.Description, dr.ApplyRules, dr.Content, dr.CreatedAt, dr.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("upsert directive %s:%s: %w", d.Kind, d.Name, err)
		}
	}

	return tx.Commit()
}

func (r *Registry) ListDirectives(ctx context.Context, projectID string) ([]project.Directive, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, project_id, kind, name, description, apply_rules, content
		FROM directives WHERE project_id = ? ORDER BY kind, name`, projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list directives: %w", err)
	}
	defer rows.Close()

	var directives []project.Directive
	for rows.Next() {
		var dr directiveRow
		if err := rows.Scan(&dr.ID, &dr.ProjectID, &dr.Kind, &dr.Name, &dr.Description, &dr.ApplyRules, &dr.Content); err != nil {
			return nil, fmt.Errorf("scan directive: %w", err)
		}
		directives = append(directives, toDirective(dr))
	}
	return directives, rows.Err()
}

func (r *Registry) DeleteDirectives(ctx context.Context, projectID string, refs map[string]bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete directives tx: %w", err)
	}
	defer tx.Rollback()

	for ref := range refs {
		// ref is in format "KIND:name"
		parts := splitOnce(ref, ":")
		if len(parts) != 2 {
			continue
		}
		kind, name := parts[0], parts[1]
		_, err = tx.ExecContext(ctx, `
			DELETE FROM directives WHERE project_id = ? AND kind = ? AND name = ?`,
			projectID, kind, name,
		)
		if err != nil {
			return fmt.Errorf("delete directive %s: %w", ref, err)
		}
	}

	return tx.Commit()
}

func splitOnce(s, sep string) []string {
	i := 0
	for i < len(s) && s[i:i+len(sep)] != sep {
		i++
	}
	if i >= len(s) {
		return []string{s}
	}
	return []string{s[:i], s[i+len(sep):]}
}
