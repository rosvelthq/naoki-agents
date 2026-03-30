package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	notiontracker "naokiagents/adapters/issuetracker/notion"
	"naokiagents/core/domain/project"
	"naokiagents/core/ports"
	notioninfra "naokiagents/infrastructure/notion"
)

type projectContext struct {
	env         Env
	accountID   string
	userEmail   string
	db          *sql.DB
	schemaStore ports.SchemaStore
	llm         ports.LLMClient
	logger      ports.Logger
}

type ProjectHandler struct {
	registry ports.ProjectRegistry
	pctx     projectContext
}

func NewProjectHandler(registry ports.ProjectRegistry, pctx projectContext) *ProjectHandler {
	return &ProjectHandler{
		registry: registry,
		pctx:     pctx,
	}
}

func (h *ProjectHandler) Projects(w http.ResponseWriter, r *http.Request) {
	var req CreateProjectRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	// If no name provided, list projects
	if req.Name == "" {
		h.listProjects(w, r)
		return
	}

	// Otherwise, create project
	h.createProject(w, r, req)
}

func (h *ProjectHandler) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.registry.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list projects: "+err.Error())
		return
	}

	items := make([]ProjectSummaryDTO, 0, len(projects))
	for _, p := range projects {
		items = append(items, ProjectSummaryDTO{
			Name:         p.Name,
			Repositories: len(p.Repositories),
			Isstrackers:  len(p.IssueTrackers),
		})
	}

	writeJSON(w, http.StatusOK, ProjectListResponse{Projects: items})
}

func (h *ProjectHandler) createProject(w http.ResponseWriter, r *http.Request, req CreateProjectRequest) {

	baseBranch := req.BaseBranch
	if baseBranch == "" {
		baseBranch = "main"
	}

	p := project.New(generateID(), h.pctx.accountID, req.Name, baseBranch)

	// Add repositories if provided
	var addedRepos []RepositoryDTO
	for _, repoRef := range req.Repositories {
		localPath, remote := parseRepositoryRef(repoRef.Ref)

		if remote != "" && localPath == "" {
			clonePath, err := cloneRepository(h.pctx, remote)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "clone repository: "+err.Error())
				return
			}
			localPath = clonePath
		}

		repo := project.Repository{
			ID:        generateID(),
			LocalPath: localPath,
			Remote:    remote,
		}
		p.AddRepository(repo)
		addedRepos = append(addedRepos, RepositoryDTO{
			LocalPath: localPath,
			Remote:    remote,
		})
	}

	// Add issue trackers if provided
	var addedTrackers []IsstrackerDTO
	for _, trackerRef := range req.Isstrackers {
		adapter, databaseID, err := parseIsstrackerRef(trackerRef.Ref)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		tracker := project.IssueTrackerRef{
			ID:          generateID(),
			Type:        adapter,
			DashboardID: databaseID,
		}
		p.AddIssueTracker(tracker)
		addedTrackers = append(addedTrackers, IsstrackerDTO{
			Adapter:    adapter,
			DatabaseID: databaseID,
			Enabled:    false,
		})
	}

	if err := h.registry.Create(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "create project: "+err.Error())
		return
	}

	// Run schema discovery for each added tracker
	for _, trackerRef := range req.Isstrackers {
		adapter, databaseID, _ := parseIsstrackerRef(trackerRef.Ref)
		if err := discoverTrackerSchema(r.Context(), h.pctx, adapter, databaseID, p); err != nil {
			// Log warning but don't fail the request
			fmt.Fprintf(os.Stderr, "warning: schema discovery failed for %s: %v\n", trackerRef.Ref, err)
		}
	}

	// Parse directives if provided (stored in conventions)
	var addedDirectives []DirectiveDTO
	for _, d := range req.Directives {
		kind, name, err := parseDirectiveRef(d.Ref)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		addedDirectives = append(addedDirectives, DirectiveDTO{
			Kind:    kind,
			Name:    name,
			Content: d.Content,
		})
	}

	resp := ProjectResponse{
		Name:         p.Name,
		BaseBranch:   p.BaseBranch,
		Repositories: addedRepos,
		Isstrackers:  addedTrackers,
		Directives:   addedDirectives,
	}

	writeJSON(w, http.StatusCreated, resp)
}

func (h *ProjectHandler) Show(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	repos := make([]RepositoryDTO, 0, len(p.Repositories))
	for _, repo := range p.Repositories {
		repos = append(repos, RepositoryDTO{
			LocalPath: repo.LocalPath,
			Remote:    repo.Remote,
		})
	}

	trackers := make([]IsstrackerDTO, 0, len(p.IssueTrackers))
	for _, t := range p.IssueTrackers {
		trackers = append(trackers, IsstrackerDTO{
			Adapter:    t.Type,
			DatabaseID: t.DashboardID,
		})
	}

	directives, err := h.registry.ListDirectives(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list directives: "+err.Error())
		return
	}

	directiveDTOs := make([]DirectiveDTO, 0, len(directives))
	for _, d := range directives {
		directiveDTOs = append(directiveDTOs, DirectiveDTO{
			Kind:    d.Kind.Lower(),
			Name:    d.Name,
			Content: d.Content,
		})
	}

	resp := ProjectResponse{
		Name:         p.Name,
		BaseBranch:   p.BaseBranch,
		Repositories: repos,
		Isstrackers:  trackers,
		Directives:   directiveDTOs,
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *ProjectHandler) Delete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	if err := h.registry.Delete(r.Context(), p.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "delete project: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, ErrorResponse{Error: message})
}

func generateID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func parseRepositoryRef(ref string) (localPath, remote string) {
	if strings.HasPrefix(ref, "git@") || strings.HasPrefix(ref, "https://") {
		return "", ref
	}
	return ref, ""
}

func parseIsstrackerRef(ref string) (adapter, databaseID string, err error) {
	parts := strings.SplitN(ref, "@", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid isstracker ref format: %s (expected adapter@database_id)", ref)
	}
	return parts[0], parts[1], nil
}

func parseDirectiveRef(ref string) (kind, name string, err error) {
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid directive ref format: %s (expected kind:name)", ref)
	}
	return parts[0], parts[1], nil
}

func cloneRepository(pctx projectContext, remote string) (string, error) {
	repoBasePath := pctx.env.DefaultRepoPath
	if repoBasePath == "" {
		return "", fmt.Errorf("default-repository-path not configured in .naoki.json")
	}

	repoBasePath = pctx.env.ResolveTemplatePath(repoBasePath, pctx.userEmail)
	repoName := repoNameFromRemote(remote)
	clonePath := filepath.Join(repoBasePath, repoName)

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

func repoNameFromRemote(remote string) string {
	if i := strings.LastIndex(remote, "/"); i >= 0 {
		remote = remote[i+1:]
	} else if i := strings.LastIndex(remote, ":"); i >= 0 {
		remote = remote[i+1:]
	}
	return strings.TrimSuffix(remote, ".git")
}

func (h *ProjectHandler) AddDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddDirectivesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Directives) == 0 {
		writeError(w, http.StatusBadRequest, "at least one directive required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	var directives []project.Directive
	var response []DirectiveDTO

	for _, d := range req.Directives {
		kind, dname, err := parseDirectiveRef(d.Ref)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		kindEnum, ok := project.ParseDirectiveKind(kind)
		if !ok {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid directive kind: %s (valid: command, convention, rule, workflow, guide)", kind))
			return
		}

		directive := project.Directive{
			ID:        generateID(),
			ProjectID: p.ID,
			Kind:      kindEnum,
			Name:      dname,
			Content:   d.Content,
		}
		directives = append(directives, directive)
		response = append(response, DirectiveDTO{
			Kind:    kind,
			Name:    dname,
			Content: d.Content,
		})
	}

	if err := h.registry.UpsertDirectives(r.Context(), p.ID, directives); err != nil {
		writeError(w, http.StatusInternalServerError, "upsert directives: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, DirectivesResponse{Directives: response})
}

func (h *ProjectHandler) Repositories(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	var req AddRepositoriesRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	// If no repositories provided, return the list
	if len(req.Repositories) == 0 {
		response := make([]RepositoryDTO, 0, len(p.Repositories))
		for _, r := range p.Repositories {
			response = append(response, RepositoryDTO{
				LocalPath: r.LocalPath,
				Remote:    r.Remote,
			})
		}
		writeJSON(w, http.StatusOK, RepositoriesResponse{Repositories: response})
		return
	}

	// Otherwise, add the repositories
	var response []RepositoryDTO
	for _, repoRef := range req.Repositories {
		localPath, remote := parseRepositoryRef(repoRef.Ref)

		if remote != "" && localPath == "" {
			clonePath, err := cloneRepository(h.pctx, remote)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "clone repository: "+err.Error())
				return
			}
			localPath = clonePath
		}

		repo := project.Repository{
			ID:        generateID(),
			LocalPath: localPath,
			Remote:    remote,
		}
		p.AddRepository(repo)
		response = append(response, RepositoryDTO{
			LocalPath: localPath,
			Remote:    remote,
		})
	}

	if err := h.registry.Update(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, RepositoriesResponse{Repositories: response})
}

func (h *ProjectHandler) RemoveRepositories(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddRepositoriesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Repositories) == 0 {
		writeError(w, http.StatusBadRequest, "at least one repository ref required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	for _, repoRef := range req.Repositories {
		localPath, remote := parseRepositoryRef(repoRef.Ref)
		var newRepos []project.Repository
		for _, r := range p.Repositories {
			match := false
			if localPath != "" && r.LocalPath == localPath {
				match = true
			}
			if remote != "" && r.Remote == remote {
				match = true
			}
			if !match {
				newRepos = append(newRepos, r)
			}
		}
		p.Repositories = newRepos
	}

	if err := h.registry.Update(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ProjectHandler) Isstrackers(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	var req AddIsstackersRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	// If no isstrackers provided, return the list
	if len(req.Isstrackers) == 0 {
		response := make([]IsstrackerDTO, 0, len(p.IssueTrackers))
		for _, t := range p.IssueTrackers {
			response = append(response, IsstrackerDTO{
				Adapter:    t.Type,
				DatabaseID: t.DashboardID,
			})
		}
		writeJSON(w, http.StatusOK, IsstackersResponse{Isstrackers: response})
		return
	}

	// Otherwise, add the isstrackers
	var response []IsstrackerDTO
	for _, t := range req.Isstrackers {
		adapter, databaseID, err := parseIsstrackerRef(t.Ref)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		tracker := project.IssueTrackerRef{
			ID:          generateID(),
			Type:        adapter,
			DashboardID: databaseID,
		}
		p.AddIssueTracker(tracker)
		response = append(response, IsstrackerDTO{
			Adapter:    adapter,
			DatabaseID: databaseID,
		})
	}

	if err := h.registry.Update(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	// Run schema discovery for each added tracker
	for _, t := range req.Isstrackers {
		adapter, databaseID, _ := parseIsstrackerRef(t.Ref)
		if err := discoverTrackerSchema(r.Context(), h.pctx, adapter, databaseID, p); err != nil {
			fmt.Fprintf(os.Stderr, "warning: schema discovery failed for %s: %v\n", t.Ref, err)
		}
	}

	writeJSON(w, http.StatusOK, IsstackersResponse{Isstrackers: response})
}

func (h *ProjectHandler) RemoveIsstrackers(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddIsstackersRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Isstrackers) == 0 {
		writeError(w, http.StatusBadRequest, "at least one isstracker ref required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	for _, t := range req.Isstrackers {
		adapter, databaseID, err := parseIsstrackerRef(t.Ref)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		var newTrackers []project.IssueTrackerRef
		for _, tr := range p.IssueTrackers {
			if tr.Type != adapter || tr.DashboardID != databaseID {
				newTrackers = append(newTrackers, tr)
			}
		}
		p.IssueTrackers = newTrackers
	}

	if err := h.registry.Update(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ProjectHandler) RemoveDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddDirectivesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Directives) == 0 {
		writeError(w, http.StatusBadRequest, "at least one directive ref required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	// Build list of refs to remove
	toRemove := make(map[string]bool)
	for _, d := range req.Directives {
		kind, dname, err := parseDirectiveRef(d.Ref)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		kindEnum, ok := project.ParseDirectiveKind(kind)
		if !ok {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid directive kind: %s", kind))
			return
		}
		toRemove[string(kindEnum)+":"+dname] = true
	}

	if err := h.registry.DeleteDirectives(r.Context(), p.ID, toRemove); err != nil {
		writeError(w, http.StatusInternalServerError, "delete directives: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ProjectHandler) ListDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req ListDirectivesRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	directives, err := h.registry.ListDirectives(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list directives: "+err.Error())
		return
	}

	var response []DirectiveDTO
	for _, d := range directives {
		if req.Kind != "" && d.Kind.Lower() != req.Kind {
			continue
		}
		response = append(response, DirectiveDTO{
			Kind:    d.Kind.Lower(),
			Name:    d.Name,
			Content: d.Content,
		})
	}

	if response == nil {
		response = []DirectiveDTO{}
	}

	writeJSON(w, http.StatusOK, DirectivesResponse{Directives: response})
}

func discoverTrackerSchema(ctx context.Context, pctx projectContext, adapter, dashboardID string, p *project.Project) error {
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
