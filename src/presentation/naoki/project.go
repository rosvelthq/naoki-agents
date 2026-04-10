package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"naokiagents/core/domain/project"
	"naokiagents/core/ports/output"

	notiontracker "naokiagents/adapters/issuetracker/notion"
	notioninfra "naokiagents/infrastructure/notion"
)

// projectContext carries session info for project commands.
type projectContext struct {
	env         Env
	accountID   string
	userEmail   string
	db          *sql.DB
	schemaStore output.SchemaStore
	llm         output.LLMClient
	logger      output.Logger
}

func runProjectCommand(ctx context.Context, registry output.ProjectRegistry, pctx projectContext, args []string) error {
	if len(args) == 0 {
		printProjectUsage()
		return nil
	}

	switch args[0] {
	case "create":
		return cmdProjectCreate(ctx, registry, pctx, args[1:])
	case "list":
		return cmdProjectList(ctx, registry)
	default:
		// args[0] is a project name
		if len(args) < 2 {
			return fmt.Errorf("expected subcommand after project name")
		}
		projectName := args[0]
		subCmd := args[1]
		subArgs := args[2:]

		switch subCmd {
		case "show":
			return cmdProjectShow(ctx, registry, projectName)
		case "delete":
			return cmdProjectDelete(ctx, registry, projectName)
		case "repository":
			return runRepositoryCommand(ctx, registry, pctx, projectName, subArgs)
		case "isstracker":
			return runIsstrackerCommand(ctx, registry, pctx, projectName, subArgs)
		default:
			return fmt.Errorf("unknown project subcommand: %s", subCmd)
		}
	}
}

func printProjectUsage() {
	fmt.Println("Usage: naoki project <command> [arguments]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  create <name> [--base-branch <branch>]    Create a new project")
	fmt.Println("  list                                      List all projects")
	fmt.Println("  <name> show                               Show project details")
	fmt.Println("  <name> delete                             Delete a project")
	fmt.Println("  <name> repository add <refs...>           Add repositories")
	fmt.Println("  <name> repository list                    List repositories")
	fmt.Println("  <name> repository remove <refs...>        Remove repositories")
	fmt.Println("  <name> isstracker add <refs...>           Add issue trackers")
	fmt.Println("  <name> isstracker remove <refs...>        Remove issue trackers")
	fmt.Println("  <name> isstracker <ref> enable            Enable an issue tracker")
	fmt.Println("  <name> isstracker <ref> disable           Disable an issue tracker")
	fmt.Println("  <name> isstracker <ref> sync:metamaps     Rediscover schema mappings")
}

func cmdProjectCreate(ctx context.Context, registry output.ProjectRegistry, pctx projectContext, args []string) error {
	if len(args) == 0 {
		return errors.New("project name required")
	}

	name := args[0]
	baseBranch := "main"

	for i := 1; i < len(args); i++ {
		if args[i] == "--base-branch" && i+1 < len(args) {
			baseBranch = args[i+1]
			i++
		}
	}

	p := project.New(generateID(), pctx.accountID, name, baseBranch)
	if err := registry.Create(ctx, p); err != nil {
		return fmt.Errorf("create project: %w", err)
	}

	return outputJSON(map[string]any{
		"name":       p.Name,
		"baseBranch": p.BaseBranch,
	})
}

func cmdProjectList(ctx context.Context, registry output.ProjectRegistry) error {
	projects, err := registry.List(ctx)
	if err != nil {
		return fmt.Errorf("list projects: %w", err)
	}

	items := make([]map[string]any, 0, len(projects))
	for _, p := range projects {
		items = append(items, map[string]any{
			"name":         p.Name,
			"repositories": len(p.Repositories),
			"isstrackers":  len(p.IssueTrackers),
		})
	}

	return outputJSON(map[string]any{"projects": items})
}

func cmdProjectShow(ctx context.Context, registry output.ProjectRegistry, name string) error {
	p, err := registry.Get(ctx, name)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", name)
	}

	repos := make([]map[string]any, 0, len(p.Repositories))
	for _, r := range p.Repositories {
		repos = append(repos, map[string]any{
			"localPath": r.LocalPath,
			"remote":    r.Remote,
		})
	}

	trackers := make([]map[string]any, 0, len(p.IssueTrackers))
	for _, t := range p.IssueTrackers {
		trackers = append(trackers, map[string]any{
			"adapter":     t.Type,
			"dashboardId": t.DashboardID,
			"enabled":     t.Enabled,
		})
	}

	return outputJSON(map[string]any{
		"name":         p.Name,
		"baseBranch":   p.BaseBranch,
		"repositories": repos,
		"isstrackers":  trackers,
	})
}

func cmdProjectDelete(ctx context.Context, registry output.ProjectRegistry, name string) error {
	if err := registry.Delete(ctx, name); err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	return nil
}

func runRepositoryCommand(ctx context.Context, registry output.ProjectRegistry, pctx projectContext, projectName string, args []string) error {
	if len(args) == 0 {
		return errors.New("repository subcommand required: add, list, remove")
	}

	switch args[0] {
	case "add":
		return cmdRepositoryAdd(ctx, registry, pctx, projectName, args[1:])
	case "list":
		return cmdRepositoryList(ctx, registry, projectName)
	case "remove":
		return cmdRepositoryRemove(ctx, registry, projectName, args[1:])
	default:
		return fmt.Errorf("unknown repository subcommand: %s", args[0])
	}
}

func cmdRepositoryAdd(ctx context.Context, registry output.ProjectRegistry, pctx projectContext, projectName string, refs []string) error {
	if len(refs) == 0 {
		return errors.New("at least one repository ref required")
	}

	p, err := registry.GetByName(ctx, projectName)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", projectName)
	}

	added := make([]map[string]any, 0, len(refs))
	for _, ref := range refs {
		localPath, remote := parseRepositoryRef(ref)

		// If it's a remote URL, clone into the configured repository path
		if remote != "" && localPath == "" {
			clonePath, err := cloneRepository(pctx, remote)
			if err != nil {
				return fmt.Errorf("clone repository: %w", err)
			}
			localPath = clonePath
		}

		id := generateID()
		repo := project.Repository{
			ID:        id,
			LocalPath: localPath,
			Remote:    remote,
		}
		p.AddRepository(repo)
		added = append(added, map[string]any{
			"localPath": localPath,
			"remote":    remote,
		})
	}

	if err := registry.Update(ctx, p); err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	return outputJSON(map[string]any{"repositories": added})
}

// cloneRepository clones a remote into the default-repository-path from .naoki.json.
func cloneRepository(pctx projectContext, remote string) (string, error) {
	repoBasePath := pctx.env.DefaultRepoPath
	if repoBasePath == "" {
		return "", fmt.Errorf("default-repository-path not configured in .naoki.json")
	}

	repoBasePath = pctx.env.ResolveTemplatePath(repoBasePath, pctx.userEmail)
	repoName := repoNameFromRemote(remote)
	clonePath := filepath.Join(repoBasePath, repoName)

	// If already cloned, just return the path
	if _, err := os.Stat(filepath.Join(clonePath, ".git")); err == nil {
		return clonePath, nil
	}

	if err := os.MkdirAll(repoBasePath, 0o755); err != nil {
		return "", fmt.Errorf("create repository directory: %w", err)
	}

	cmd := exec.Command("git", "clone", remote, clonePath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git clone %s: %w", remote, err)
	}

	return clonePath, nil
}

// repoNameFromRemote extracts the repository name from a git remote URL.
// e.g. "git@github.com:org/repo.git" → "repo"
// e.g. "https://github.com/org/repo.git" → "repo"
func repoNameFromRemote(remote string) string {
	// Handle SSH: git@github.com:org/repo.git
	if i := strings.LastIndex(remote, "/"); i >= 0 {
		remote = remote[i+1:]
	} else if i := strings.LastIndex(remote, ":"); i >= 0 {
		remote = remote[i+1:]
	}
	return strings.TrimSuffix(remote, ".git")
}

func cmdRepositoryList(ctx context.Context, registry output.ProjectRegistry, projectName string) error {
	p, err := registry.GetByName(ctx, projectName)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", projectName)
	}

	repos := make([]map[string]any, 0, len(p.Repositories))
	for _, r := range p.Repositories {
		repos = append(repos, map[string]any{
			"localPath": r.LocalPath,
			"remote":    r.Remote,
		})
	}

	return outputJSON(map[string]any{"repositories": repos})
}

func cmdRepositoryRemove(ctx context.Context, registry output.ProjectRegistry, projectName string, refs []string) error {
	if len(refs) == 0 {
		return errors.New("at least one repository ref required")
	}

	p, err := registry.GetByName(ctx, projectName)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", projectName)
	}

	for _, ref := range refs {
		localPath, remote := parseRepositoryRef(ref)
		// Remove by matching localPath or remote
		var newRepos []project.Repository
		for _, r := range p.Repositories {
			if r.LocalPath != localPath && r.Remote != remote {
				newRepos = append(newRepos, r)
			}
		}
		p.Repositories = newRepos
	}

	if err := registry.Update(ctx, p); err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	return nil
}

func runIsstrackerCommand(ctx context.Context, registry output.ProjectRegistry, pctx projectContext, projectName string, args []string) error {
	if len(args) == 0 {
		return errors.New("isstracker subcommand required: add, remove, or <ref> <action>")
	}

	switch args[0] {
	case "add":
		return cmdIsstrackerAdd(ctx, registry, pctx, projectName, args[1:])
	case "remove":
		return cmdIsstrackerRemove(ctx, registry, projectName, args[1:])
	default:
		// args[0] is a tracker ref (e.g. "notion@abc123"), args[1] is the action
		if len(args) < 2 {
			return fmt.Errorf("expected action after tracker ref: enable, disable, sync:metamaps")
		}
		ref := args[0]
		action := args[1]
		switch action {
		case "enable":
			return cmdIsstrackerSetEnabled(ctx, registry, projectName, ref, true)
		case "disable":
			return cmdIsstrackerSetEnabled(ctx, registry, projectName, ref, false)
		case "sync:metamaps":
			return cmdIsstrackerSyncMetamaps(ctx, registry, pctx, projectName, ref)
		default:
			return fmt.Errorf("unknown isstracker action: %s", action)
		}
	}
}

func cmdIsstrackerAdd(ctx context.Context, registry output.ProjectRegistry, pctx projectContext, projectName string, refs []string) error {
	if len(refs) == 0 {
		return errors.New("at least one isstracker ref required")
	}

	p, err := registry.GetByName(ctx, projectName)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", projectName)
	}

	added := make([]map[string]any, 0, len(refs))
	for _, ref := range refs {
		adapter, databaseID, err := parseIsstrackerRef(ref)
		if err != nil {
			return err
		}
		id := generateID()
		tracker := project.IssueTrackerRef{
			ID:          id,
			Type:        adapter,
			DashboardID: databaseID,
		}
		p.AddIssueTracker(tracker)
		added = append(added, map[string]any{
			"adapter":    adapter,
			"databaseId": databaseID,
			"enabled":    false,
		})
	}

	if err := registry.Update(ctx, p); err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	// Run schema discovery for each added tracker
	for _, ref := range refs {
		adapter, databaseID, _ := parseIsstrackerRef(ref)
		if err := discoverTrackerSchema(ctx, pctx, adapter, databaseID, p); err != nil {
			fmt.Fprintf(os.Stderr, "warning: schema discovery failed for %s: %v\n", ref, err)
		}
	}

	return outputJSON(map[string]any{"isstrackers": added})
}

func discoverTrackerSchema(ctx context.Context, pctx projectContext, adapter, dashboardID string, p *project.Project) error {
	// Find the tracker ID that was just added
	var trackerID string
	for _, t := range p.IssueTrackers {
		if t.Type == adapter && t.DashboardID == dashboardID {
			trackerID = t.ID
			break
		}
	}
	if trackerID == "" {
		return fmt.Errorf("tracker not found after add")
	}

	switch adapter {
	case "notion", "":
		if pctx.env.NotionToken == "" {
			return fmt.Errorf("NAOKI_ENVS__NOTION_TOKEN required for schema discovery")
		}
		client := notioninfra.NewClient(notioninfra.Config{Token: pctx.env.NotionToken})
		tracker := notiontracker.NewTracker(client, notiontracker.DefaultConfig())
		return discoverSchema(ctx, pctx.db, client, pctx.schemaStore, pctx.llm, pctx.logger, tracker, trackerID, dashboardID)
	default:
		return fmt.Errorf("schema discovery not supported for %s", adapter)
	}
}

func cmdIsstrackerSetEnabled(ctx context.Context, registry output.ProjectRegistry, projectName, ref string, enabled bool) error {
	adapter, databaseID, err := parseIsstrackerRef(ref)
	if err != nil {
		return err
	}

	p, err := registry.GetByName(ctx, projectName)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", projectName)
	}

	found := false
	for i, t := range p.IssueTrackers {
		if t.Type == adapter && t.DashboardID == databaseID {
			p.IssueTrackers[i].Enabled = enabled
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("tracker not found: %s", ref)
	}

	if err := registry.Update(ctx, p); err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	return outputJSON(map[string]any{
		"adapter":    adapter,
		"databaseId": databaseID,
		"enabled":    enabled,
	})
}

func cmdIsstrackerSyncMetamaps(ctx context.Context, registry output.ProjectRegistry, pctx projectContext, projectName, ref string) error {
	adapter, databaseID, err := parseIsstrackerRef(ref)
	if err != nil {
		return err
	}

	p, err := registry.GetByName(ctx, projectName)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", projectName)
	}

	if err := discoverTrackerSchema(ctx, pctx, adapter, databaseID, p); err != nil {
		return fmt.Errorf("schema discovery failed for %s: %w", ref, err)
	}

	return outputJSON(map[string]any{
		"adapter":    adapter,
		"databaseId": databaseID,
		"status":     "discovered",
	})
}

func cmdIsstrackerRemove(ctx context.Context, registry output.ProjectRegistry, projectName string, refs []string) error {
	if len(refs) == 0 {
		return errors.New("at least one isstracker ref required")
	}

	p, err := registry.GetByName(ctx, projectName)
	if err != nil {
		return fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return fmt.Errorf("project not found: %s", projectName)
	}

	for _, ref := range refs {
		adapter, databaseID, err := parseIsstrackerRef(ref)
		if err != nil {
			return err
		}
		// Remove by matching adapter and databaseID
		var newTrackers []project.IssueTrackerRef
		for _, t := range p.IssueTrackers {
			if t.Type != adapter || t.DashboardID != databaseID {
				newTrackers = append(newTrackers, t)
			}
		}
		p.IssueTrackers = newTrackers
	}

	if err := registry.Update(ctx, p); err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	return nil
}

// parseRepositoryRef parses a repository reference.
// If it's a local path, remote is derived. If it's an SSH URL, localPath is empty for now.
func parseRepositoryRef(ref string) (localPath, remote string) {
	if strings.HasPrefix(ref, "git@") || strings.HasPrefix(ref, "https://") {
		// SSH or HTTPS URL
		return "", ref
	}
	// Local path - remote would need to be resolved from git config
	return ref, ""
}

// parseIsstrackerRef parses an isstracker reference in format "adapter@database_id".
func parseIsstrackerRef(ref string) (adapter, databaseID string, err error) {
	parts := strings.SplitN(ref, "@", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid isstracker ref format: %s (expected adapter@database_id)", ref)
	}
	return parts[0], parts[1], nil
}

func outputJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func generateID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}
