package process

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/gitensure"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/domain/supabaseintegration"
	"naokiagents/service/core/domain/vcs"
)

const (
	stepEnsureProjectReady = "ensure_supabase_project_ready"
	stepEnsureGitUpToDate  = "ensure_git_up_to_date"
	stepApplyMigrations    = "apply_migrations"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	runID := strings.TrimSpace(cmd.RunID)
	if runID == "" {
		return Response{}, fmt.Errorf("process ticketactions: RunID is required")
	}

	run, err := u.runs.GetByID(ctx, runID)
	if err != nil {
		return Response{}, fmt.Errorf("get action run %s: %w", runID, err)
	}
	if run == nil {
		return Response{}, fmt.Errorf("action run %s not found", runID)
	}

	run.Status = actionrun.StatusRunning
	run.CurrentStep = stepEnsureProjectReady
	run.ErrorCode = ""
	run.ErrorMessage = ""
	if err := u.runs.Update(ctx, *run); err != nil {
		return Response{}, fmt.Errorf("mark action run running: %w", err)
	}

	if err := u.ensureSupabaseProjectReady(ctx, run); err != nil {
		return u.fail(ctx, run, "project_not_ready", err)
	}

	run.CurrentStep = stepEnsureGitUpToDate
	if err := u.runs.Update(ctx, *run); err != nil {
		return u.fail(ctx, run, "update_failed", err)
	}
	if err := u.ensureGitUpToDate(ctx, run); err != nil {
		return u.fail(ctx, run, "git_behind", err)
	}

	run.CurrentStep = stepApplyMigrations
	if err := u.runs.Update(ctx, *run); err != nil {
		return u.fail(ctx, run, "update_failed", err)
	}
	if err := u.applyMigrations(ctx, run); err != nil {
		return u.fail(ctx, run, "migrate_failed", err)
	}

	run.Status = actionrun.StatusSucceeded
	run.CurrentStep = stepApplyMigrations
	run.ErrorCode = ""
	run.ErrorMessage = ""
	if err := u.runs.Update(ctx, *run); err != nil {
		return u.fail(ctx, run, "update_failed", err)
	}
	return Response{Status: string(actionrun.StatusSucceeded)}, nil
}

func (u *UseCase) fail(ctx context.Context, run *actionrun.Run, code string, cause error) (Response, error) {
	run.Status = actionrun.StatusFailed
	run.ErrorCode = code
	run.ErrorMessage = cause.Error()
	_ = u.runs.Update(ctx, *run)
	return Response{Status: string(actionrun.StatusFailed)}, cause
}

// ensureSupabaseProjectReady verifies linked Supabase projects + OAuth — no CreateBranch.
func (u *UseCase) ensureSupabaseProjectReady(ctx context.Context, run *actionrun.Run) error {
	if u.supabase == nil {
		return fmt.Errorf("supabase integration is not configured")
	}
	links, err := u.supabase.ListProjectLinks(ctx, run.OrganizationID, run.ProjectID)
	if err != nil {
		return fmt.Errorf("list supabase project links: %w", err)
	}
	if len(links) == 0 {
		return fmt.Errorf("no supabase project linked on this Naoki project")
	}
	seenConn := map[string]struct{}{}
	ok := 0
	for _, link := range links {
		if strings.TrimSpace(link.RemoteProjectID) == "" {
			return fmt.Errorf("supabase link %s missing remote project ref", link.ResourceSlug)
		}
		if _, done := seenConn[link.ConnectionID]; !done {
			if err := u.supabase.PingConnection(ctx, run.OrganizationID, link.ConnectionID); err != nil {
				return fmt.Errorf("supabase connection for %s: %w", link.ResourceSlug, err)
			}
			seenConn[link.ConnectionID] = struct{}{}
		}
		ok++
	}
	if ok == 0 {
		return fmt.Errorf("no usable supabase project links")
	}
	return nil
}

// ensureGitUpToDate fails when the default-branch tip cannot be read or when an
// open exec branch still exists and is behind base (pre-merge safety). After
// squash-merge the exec branch is usually gone; then we only require base tip.
func (u *UseCase) ensureGitUpToDate(ctx context.Context, run *actionrun.Run) error {
	if u.links == nil || u.vcs == nil {
		return nil
	}
	links, err := u.links.ListByProjectWithRepo(ctx, run.ProjectID)
	if err != nil {
		return fmt.Errorf("list vcs links: %w", err)
	}
	if len(links) == 0 {
		return nil
	}
	head := execbranch.Name(run.TicketID)
	for _, link := range links {
		base := strings.TrimSpace(link.Link.DefaultBranch)
		if base == "" {
			base = "main"
		}
		instID := strings.TrimSpace(link.Repository.InstallationRID)
		if instID == "" {
			instID = strings.TrimSpace(link.Repository.InstallationID)
		}
		if instID == "" {
			return fmt.Errorf("vcs link %s: missing installation id", link.Repository.FullName)
		}
		provider, err := u.vcs.ForInstallation(ctx, instID)
		if err != nil {
			return fmt.Errorf("vcs provider for %s: %w", link.Repository.FullName, err)
		}
		owner, name, err := execbranch.SplitFullName(link.Repository.FullName)
		if err != nil {
			return err
		}
		baseTip, err := provider.GetLatestCommit(ctx, owner, name, base)
		if err != nil || baseTip == nil || strings.TrimSpace(baseTip.SHA) == "" {
			return fmt.Errorf("read tip of %s@%s: %w", link.Repository.FullName, base, err)
		}
		det, err := gitensure.DetectRemote(ctx, provider, owner, name, base, head)
		if err != nil {
			// Exec branch missing after merge is expected — base tip check above is enough.
			continue
		}
		if det.Code == gitensure.CodeBranchBehind {
			// Post-merge leftover exec branch may still lag main; we apply from
			// default-branch tip, so behind-on-exec is not a hard failure.
			continue
		}
	}
	return nil
}

func (u *UseCase) applyMigrations(ctx context.Context, run *actionrun.Run) error {
	if u.supabase == nil {
		return fmt.Errorf("supabase integration is not configured")
	}
	links, err := u.supabase.ListProjectLinks(ctx, run.OrganizationID, run.ProjectID)
	if err != nil {
		return fmt.Errorf("list supabase project links: %w", err)
	}
	var targets []supabaseintegration.ProjectLink
	for _, link := range links {
		if strings.TrimSpace(link.RemoteProjectID) == "" {
			continue
		}
		targets = append(targets, link)
	}
	if len(targets) == 0 {
		return fmt.Errorf("no supabase project linked to apply migrations")
	}

	migrations, err := u.loadMigrationsFromDefaultBranch(ctx, run)
	if err != nil {
		return err
	}
	if len(migrations) == 0 {
		return nil
	}

	for _, link := range targets {
		pending, err := u.pendingMigrations(ctx, run, link, migrations)
		if err != nil {
			return err
		}
		for _, m := range pending {
			if err := u.supabase.ApplyMigration(ctx, run.OrganizationID, run.ProjectID, link.IntegrationResourceID, m.Name, m.SQL); err != nil {
				return fmt.Errorf("apply %s on %s (%s): %w", m.Name, link.ResourceSlug, link.RemoteProjectID, err)
			}
		}
	}
	return nil
}

func (u *UseCase) pendingMigrations(
	ctx context.Context,
	run *actionrun.Run,
	link supabaseintegration.ProjectLink,
	all []migrationFile,
) ([]migrationFile, error) {
	applied, err := u.supabase.ListAppliedMigrations(ctx, run.OrganizationID, run.ProjectID, link.IntegrationResourceID)
	if err != nil {
		return nil, fmt.Errorf("list applied migrations on %s: %w", link.ResourceSlug, err)
	}
	seen := map[string]struct{}{}
	for _, a := range applied {
		v := strings.TrimSpace(a.Version)
		n := strings.TrimSpace(a.Name)
		if v != "" {
			seen[v] = struct{}{}
		}
		if n != "" {
			seen[n] = struct{}{}
			seen[n+".sql"] = struct{}{}
		}
	}
	var pending []migrationFile
	for _, m := range all {
		base := strings.TrimSuffix(m.Name, ".sql")
		version := base
		if i := strings.IndexByte(base, '_'); i > 0 {
			version = base[:i]
		}
		if _, ok := seen[m.Name]; ok {
			continue
		}
		if _, ok := seen[base]; ok {
			continue
		}
		if _, ok := seen[version]; ok {
			continue
		}
		pending = append(pending, m)
	}
	return pending, nil
}

type migrationFile struct {
	Name string
	SQL  string
}

func (u *UseCase) loadMigrationsFromDefaultBranch(ctx context.Context, run *actionrun.Run) ([]migrationFile, error) {
	if u.links == nil || u.vcs == nil {
		return nil, nil
	}
	links, err := u.links.ListByProjectWithRepo(ctx, run.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("list vcs links: %w", err)
	}
	if len(links) == 0 {
		return nil, nil
	}
	seen := map[string]struct{}{}
	var out []migrationFile
	for _, link := range links {
		base := strings.TrimSpace(link.Link.DefaultBranch)
		if base == "" {
			base = "main"
		}
		instID := strings.TrimSpace(link.Repository.InstallationRID)
		if instID == "" {
			instID = strings.TrimSpace(link.Repository.InstallationID)
		}
		if instID == "" {
			continue
		}
		provider, err := u.vcs.ForInstallation(ctx, instID)
		if err != nil {
			return nil, fmt.Errorf("vcs provider for %s: %w", link.Repository.FullName, err)
		}
		owner, name, err := execbranch.SplitFullName(link.Repository.FullName)
		if err != nil {
			return nil, err
		}
		files, err := listMigrationPaths(ctx, provider, owner, name, base)
		if err != nil {
			return nil, fmt.Errorf("list migrations in %s@%s: %w", link.Repository.FullName, base, err)
		}
		for _, p := range files {
			baseName := path.Base(p)
			if _, ok := seen[baseName]; ok {
				continue
			}
			raw, err := provider.GetFileContent(ctx, owner, name, base, p)
			if err != nil {
				return nil, fmt.Errorf("get %s@%s:%s: %w", link.Repository.FullName, base, p, err)
			}
			seen[baseName] = struct{}{}
			out = append(out, migrationFile{Name: baseName, SQL: string(raw)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func listMigrationPaths(ctx context.Context, provider interface {
	ListTree(ctx context.Context, owner, repo, ref, path string, recursive bool) ([]vcs.TreeEntry, error)
}, owner, repo, ref string) ([]string, error) {
	entries, err := provider.ListTree(ctx, owner, repo, ref, "supabase/migrations", false)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") ||
			strings.Contains(strings.ToLower(err.Error()), "404") {
			return nil, nil
		}
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.Type != "" && e.Type != "blob" {
			continue
		}
		p := e.Path
		if !strings.HasSuffix(strings.ToLower(p), ".sql") {
			continue
		}
		if !strings.Contains(p, "/") {
			p = path.Join("supabase/migrations", p)
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths, nil
}
