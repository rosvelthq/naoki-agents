package projects

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"naokiagents/core/domain/project"
	"naokiagents/core/ports/output"

	"naokiagents/adapters/httpapi/platform/internal/httputil"
)

// Config carries every dependency the projects handler needs.
type Config struct {
	Registry    output.ProjectRegistry
	AccountID   string
	UserEmail   string
	DB          *sql.DB
	SchemaStore output.SchemaStore
	LLM         output.LLMClient
	Logger      output.Logger

	// Repository cloning
	DefaultRepoPath string
	NaokiPath       string

	// Schema discovery
	NotionToken string
}

// Handler implements all project-scoped HTTP endpoints.
type Handler struct {
	registry    output.ProjectRegistry
	accountID   string
	userEmail   string
	db          *sql.DB
	schemaStore output.SchemaStore
	llm         output.LLMClient
	logger      output.Logger

	defaultRepoPath string
	naokiPath       string
	notionToken     string
}

// NewHandler creates a Handler from the given configuration.
func NewHandler(cfg Config) *Handler {
	return &Handler{
		registry:        cfg.Registry,
		accountID:       cfg.AccountID,
		userEmail:       cfg.UserEmail,
		db:              cfg.DB,
		schemaStore:     cfg.SchemaStore,
		llm:             cfg.LLM,
		logger:          cfg.Logger,
		defaultRepoPath: cfg.DefaultRepoPath,
		naokiPath:       cfg.NaokiPath,
		notionToken:     cfg.NotionToken,
	}
}

// ---------------------------------------------------------------------------
// Projects — create / list
// ---------------------------------------------------------------------------

// Create handles POST /v1/projects.
// If the body is empty or has no name, it falls through to List.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateProjectRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	if req.Name == "" {
		h.List(w, r)
		return
	}

	h.createProject(w, r, req)
}

// List handles POST /v1/projects/list (or the no-name fallback from Create).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	projects, err := h.registry.List(r.Context())
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "list projects: "+err.Error())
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

	httputil.WriteJSON(w, http.StatusOK, ProjectListResponse{Projects: items})
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request, req CreateProjectRequest) {
	baseBranch := req.BaseBranch
	if baseBranch == "" {
		baseBranch = "main"
	}

	p := project.New(generateID(), h.accountID, req.Name, baseBranch)

	// Repositories
	var addedRepos []RepositoryDTO
	for _, repoRef := range req.Repositories {
		localPath, remote := parseRepositoryRef(repoRef.Ref)

		if remote != "" && localPath == "" {
			clonePath, err := h.cloneRepository(remote)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "clone repository: "+err.Error())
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

	// Issue trackers
	var addedTrackers []IsstrackerDTO
	for _, trackerRef := range req.Isstrackers {
		adapter, databaseID, err := parseIsstrackerRef(trackerRef.Ref)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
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
		httputil.WriteError(w, http.StatusInternalServerError, "create project: "+err.Error())
		return
	}

	// Schema discovery (best-effort)
	for _, trackerRef := range req.Isstrackers {
		adapter, databaseID, _ := parseIsstrackerRef(trackerRef.Ref)
		if err := discoverTrackerSchema(r.Context(), h, adapter, databaseID, p); err != nil {
			fmt.Fprintf(os.Stderr, "warning: schema discovery failed for %s: %v\n", trackerRef.Ref, err)
		}
	}

	// Directives
	var addedDirectives []DirectiveDTO
	for _, d := range req.Directives {
		kind, name, err := parseDirectiveRef(d.Ref)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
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

	httputil.WriteJSON(w, http.StatusCreated, resp)
}

// ---------------------------------------------------------------------------
// Projects — show / delete
// ---------------------------------------------------------------------------

// Show handles POST /v1/projects/{name}.
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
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
		httputil.WriteError(w, http.StatusInternalServerError, "list directives: "+err.Error())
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

	httputil.WriteJSON(w, http.StatusOK, resp)
}

// Delete handles DELETE /v1/projects/{name}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	if err := h.registry.Delete(r.Context(), p.ID); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "delete project: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Repositories — add / list / remove
// ---------------------------------------------------------------------------

// AddRepositories handles POST /v1/projects/{name}/repositories.
// If the body contains no repositories it returns the current list instead.
func (h *Handler) AddRepositories(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	var req AddRepositoriesRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	// No repositories → return the list.
	if len(req.Repositories) == 0 {
		h.ListRepositories(w, r)
		return
	}

	var response []RepositoryDTO
	for _, repoRef := range req.Repositories {
		localPath, remote := parseRepositoryRef(repoRef.Ref)

		if remote != "" && localPath == "" {
			clonePath, err := h.cloneRepository(remote)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "clone repository: "+err.Error())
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
		httputil.WriteError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, RepositoriesResponse{Repositories: response})
}

// ListRepositories handles POST /v1/projects/{name}/repositories/list.
func (h *Handler) ListRepositories(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	response := make([]RepositoryDTO, 0, len(p.Repositories))
	for _, r := range p.Repositories {
		response = append(response, RepositoryDTO{
			LocalPath: r.LocalPath,
			Remote:    r.Remote,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, RepositoriesResponse{Repositories: response})
}

// RemoveRepositories handles POST /v1/projects/{name}/repositories/remove.
func (h *Handler) RemoveRepositories(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddRepositoriesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Repositories) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "at least one repository ref required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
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
		httputil.WriteError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Issue trackers — add / list / remove
// ---------------------------------------------------------------------------

// AddIsstrackers handles POST /v1/projects/{name}/isstrackers.
// If the body contains no trackers it returns the current list instead.
func (h *Handler) AddIsstrackers(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	var req AddIsstackersRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	// No trackers → return the list.
	if len(req.Isstrackers) == 0 {
		response := make([]IsstrackerDTO, 0, len(p.IssueTrackers))
		for _, t := range p.IssueTrackers {
			response = append(response, IsstrackerDTO{
				Adapter:    t.Type,
				DatabaseID: t.DashboardID,
			})
		}
		httputil.WriteJSON(w, http.StatusOK, IsstackersResponse{Isstrackers: response})
		return
	}

	var response []IsstrackerDTO
	for _, t := range req.Isstrackers {
		adapter, databaseID, err := parseIsstrackerRef(t.Ref)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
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
		httputil.WriteError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	// Schema discovery (best-effort)
	for _, t := range req.Isstrackers {
		adapter, databaseID, _ := parseIsstrackerRef(t.Ref)
		if err := discoverTrackerSchema(r.Context(), h, adapter, databaseID, p); err != nil {
			fmt.Fprintf(os.Stderr, "warning: schema discovery failed for %s: %v\n", t.Ref, err)
		}
	}

	httputil.WriteJSON(w, http.StatusOK, IsstackersResponse{Isstrackers: response})
}

// RemoveIsstrackers handles POST /v1/projects/{name}/isstrackers/remove.
func (h *Handler) RemoveIsstrackers(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddIsstackersRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Isstrackers) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "at least one isstracker ref required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	for _, t := range req.Isstrackers {
		adapter, databaseID, err := parseIsstrackerRef(t.Ref)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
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
		httputil.WriteError(w, http.StatusInternalServerError, "update project: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Directives — add / list / remove
// ---------------------------------------------------------------------------

// AddDirectives handles POST /v1/projects/{name}/directives.
func (h *Handler) AddDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddDirectivesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Directives) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "at least one directive required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	var directives []project.Directive
	var response []DirectiveDTO

	for _, d := range req.Directives {
		kind, dname, err := parseDirectiveRef(d.Ref)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		kindEnum, ok := project.ParseDirectiveKind(kind)
		if !ok {
			httputil.WriteError(w, http.StatusBadRequest, fmt.Sprintf("invalid directive kind: %s (valid: command, convention, rule, workflow, guide)", kind))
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
		httputil.WriteError(w, http.StatusInternalServerError, "upsert directives: "+err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, DirectivesResponse{Directives: response})
}

// ListDirectives handles POST /v1/projects/{name}/directives/list.
func (h *Handler) ListDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req ListDirectivesRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	directives, err := h.registry.ListDirectives(r.Context(), p.ID)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "list directives: "+err.Error())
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

	httputil.WriteJSON(w, http.StatusOK, DirectivesResponse{Directives: response})
}

// RemoveDirectives handles POST /v1/projects/{name}/directives/remove.
func (h *Handler) RemoveDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req AddDirectivesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Directives) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "at least one directive ref required")
		return
	}

	p, err := h.registry.GetByName(r.Context(), name)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "get project: "+err.Error())
		return
	}
	if p == nil {
		httputil.WriteError(w, http.StatusNotFound, "project not found: "+name)
		return
	}

	toRemove := make(map[string]bool)
	for _, d := range req.Directives {
		kind, dname, err := parseDirectiveRef(d.Ref)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		kindEnum, ok := project.ParseDirectiveKind(kind)
		if !ok {
			httputil.WriteError(w, http.StatusBadRequest, fmt.Sprintf("invalid directive kind: %s", kind))
			return
		}
		toRemove[string(kindEnum)+":"+dname] = true
	}

	if err := h.registry.DeleteDirectives(r.Context(), p.ID, toRemove); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "delete directives: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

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

func (h *Handler) cloneRepository(remote string) (string, error) {
	if h.defaultRepoPath == "" {
		return "", fmt.Errorf("default-repository-path not configured in .naoki.json")
	}

	repoBasePath := resolveTemplatePath(h.defaultRepoPath, h.naokiPath, h.userEmail)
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

func resolveTemplatePath(tmpl, naokiPath, userEmail string) string {
	s := tmpl
	s = strings.ReplaceAll(s, "{{NAOKI_PATH}}", naokiPath)
	s = strings.ReplaceAll(s, "{{NAOKI_ROOT}}", naokiPath)
	s = strings.ReplaceAll(s, "{{USER}}", userEmail)
	return s
}
