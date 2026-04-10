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
	"regexp"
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
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}

	h.createProject(w, r, req)
}

// List handles GET /v1/projects.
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

// Show handles GET /v1/projects/{name}.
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Repositories) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "at least one repository ref required")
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

// ListRepositories handles GET /v1/projects/{name}/repositories.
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

// RemoveRepositories handles DELETE /v1/projects/{name}/repositories.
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

// ListIsstrackers handles GET /v1/projects/{name}/isstrackers.
func (h *Handler) ListIsstrackers(w http.ResponseWriter, r *http.Request) {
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

	response := make([]IsstrackerDTO, 0, len(p.IssueTrackers))
	for _, t := range p.IssueTrackers {
		response = append(response, IsstrackerDTO{
			Adapter:    t.Type,
			DatabaseID: t.DashboardID,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, IsstackersResponse{Isstrackers: response})
}

// AddIsstrackers handles POST /v1/projects/{name}/isstrackers.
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Isstrackers) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "at least one isstracker ref required")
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

// RemoveIsstrackers handles DELETE /v1/projects/{name}/isstrackers.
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

// ListDirectives handles GET /v1/projects/{name}/directives.
func (h *Handler) ListDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	kindFilter := r.URL.Query().Get("kind")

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
		if kindFilter != "" && d.Kind.Lower() != kindFilter {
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

// RemoveDirectives handles DELETE /v1/projects/{name}/directives.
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

// ---------------------------------------------------------------------------
// Projects — stylesheets
// ---------------------------------------------------------------------------

// stylePatterns are common CSS/Tailwind config file patterns to detect.
var stylePatterns = []string{
	"src/styles.css",
	"src/style.css",
	"src/globals.css",
	"src/global.css",
	"src/app.css",
	"src/index.css",
	"src/styles/theme.css",
	"src/styles/tokens.css",
	"src/styles/variables.css",
	"src/styles/globals.css",
	"src/styles/global.css",
	"src/styles/colors.css",
	"src/styles/design-tokens.css",
	"src/css/theme.css",
	"src/css/variables.css",
	"src/theme.css",
	"src/variables.css",
	"app/globals.css",
	"app/global.css",
	"app/app.css",
	"styles/globals.css",
	"styles/global.css",
	"styles/theme.css",
	"styles/tokens.css",
	"styles/variables.css",
	"css/styles.css",
	"css/global.css",
	"css/theme.css",
	"css/variables.css",
	"theme.css",
	"variables.css",
	"tokens.css",
	"tailwind.config.js",
	"tailwind.config.ts",
	"tailwind.config.mjs",
	"tailwind.config.cjs",
}

// Stylesheets handles GET /v1/projects/{name}/stylesheets.
// It scans the project's repositories for common style files and returns their contents.
func (h *Handler) Stylesheets(w http.ResponseWriter, r *http.Request) {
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

	var files []StyleFileDTO
	seen := map[string]bool{}

	for _, repo := range p.Repositories {
		if repo.LocalPath == "" {
			continue
		}
		// Phase 1: scan known patterns
		for _, pattern := range stylePatterns {
			if seen[pattern] {
				continue
			}
			fullPath := filepath.Join(repo.LocalPath, pattern)
			data, err := os.ReadFile(fullPath)
			if err != nil {
				continue
			}
			seen[pattern] = true
			files = append(files, StyleFileDTO{
				Path:    pattern,
				Content: string(data),
			})
		}

		// Phase 2: follow @import in found CSS files
		for i := 0; i < len(files); i++ {
			imports := resolveImports(files[i].Content, files[i].Path)
			for _, imp := range imports {
				if seen[imp] {
					continue
				}
				fullPath := filepath.Join(repo.LocalPath, imp)
				data, err := os.ReadFile(fullPath)
				if err != nil {
					continue
				}
				seen[imp] = true
				files = append(files, StyleFileDTO{
					Path:    imp,
					Content: string(data),
				})
			}
		}
	}

	httputil.WriteJSON(w, http.StatusOK, StylesheetsResponse{Files: files})
}

// importRe matches @import "./path" or @import "path" in CSS files.
var importRe = regexp.MustCompile(`@import\s+(?:url\()?["']([^"']+)["']\)?`)

// resolveImports extracts @import paths from CSS content and resolves them
// relative to the importing file's directory.
func resolveImports(content, filePath string) []string {
	dir := filepath.Dir(filePath)
	matches := importRe.FindAllStringSubmatch(content, -1)
	var paths []string
	for _, m := range matches {
		imp := m[1]
		// Skip external URLs and CSS framework imports
		if strings.HasPrefix(imp, "http") || strings.HasPrefix(imp, "tailwindcss") {
			continue
		}
		resolved := filepath.Clean(filepath.Join(dir, imp))
		paths = append(paths, resolved)
	}
	return paths
}

// ---------------------------------------------------------------------------
// Projects — toggle issue tracker
// ---------------------------------------------------------------------------

// ToggleIsstracker handles POST /v1/projects/{name}/isstrackers/toggle.
func (h *Handler) ToggleIsstracker(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req ToggleIsstrackerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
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

	enabled := 0
	if req.Enabled {
		enabled = 1
	}
	_, err = h.db.Exec(
		"UPDATE isstrackers SET enabled = ?, updated_at = datetime('now') WHERE project_id = ? AND adapter = ? AND dashboard_id = ?",
		enabled, p.ID, req.Adapter, req.DatabaseID,
	)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "toggle tracker: "+err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]bool{"enabled": req.Enabled})
}

// ---------------------------------------------------------------------------
// Projects — clean databases
// ---------------------------------------------------------------------------

// CleanDatabases handles POST /v1/admin/clean.
// Deletes all projects, issues, jobs, events, and comments for testing.
func (h *Handler) CleanDatabases(w http.ResponseWriter, r *http.Request) {
	// Disable FK so we can delete in any order without constraint errors.
	h.db.Exec("PRAGMA foreign_keys = OFF")
	defer h.db.Exec("PRAGMA foreign_keys = ON")

	tables := []string{
		"issue_events",
		"issue_comments",
		"checkpoints",
		"jobs",
		"internal_issues",
		"issues",
		"isstracker_value_mappings",
		"isstracker_field_mappings",
		"isstracker_schemas",
		"isstrackers",
		"directives",
		"repositories",
		"projects",
	}

	for _, table := range tables {
		if _, err := h.db.Exec("DELETE FROM " + table); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, "clean "+table+": "+err.Error())
			return
		}
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---------------------------------------------------------------------------
// Projects — run script
// ---------------------------------------------------------------------------

// RunScript handles POST /v1/projects/{name}/run.
// Runs an npm script in the project's first repository directory.
func (h *Handler) RunScript(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name required")
		return
	}

	var req RunScriptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if req.Script == "" {
		httputil.WriteError(w, http.StatusBadRequest, "script name required")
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

	var repoPath string
	for _, repo := range p.Repositories {
		if repo.LocalPath != "" {
			repoPath = repo.LocalPath
			break
		}
	}
	if repoPath == "" {
		httputil.WriteError(w, http.StatusBadRequest, "no repository with local path found")
		return
	}

	// Run through shell so npm resolves node_modules/.bin properly
	shell := "/bin/sh"
	if s := os.Getenv("SHELL"); s != "" {
		shell = s
	}
	cmd := exec.Command(shell, "-lc", "npm run "+req.Script)
	cmd.Dir = repoPath

	out, err := cmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			httputil.WriteError(w, http.StatusInternalServerError, "exec: "+err.Error())
			return
		}
	}

	httputil.WriteJSON(w, http.StatusOK, RunScriptResponse{
		ExitCode: exitCode,
		Output:   string(out),
	})
}

// ---------------------------------------------------------------------------
// Projects — file tree & content
// ---------------------------------------------------------------------------

// ignoredNames are directories/files to skip when building the file tree.
var ignoredNames = map[string]bool{
	".git": true, "node_modules": true, ".next": true, "__pycache__": true,
	".DS_Store": true, "dist": true, "build": true, ".cache": true,
	".turbo": true, ".nuxt": true, ".output": true, "vendor": true,
}

// buildTree recursively builds a file tree from a directory.
// maxDepth limits recursion to prevent runaway traversal.
func buildTree(root, rel string, depth, maxDepth int) []FileNodeDTO {
	if depth > maxDepth {
		return nil
	}
	absPath := filepath.Join(root, rel)
	entries, err := os.ReadDir(absPath)
	if err != nil {
		return nil
	}

	var nodes []FileNodeDTO
	for _, e := range entries {
		if ignoredNames[e.Name()] {
			continue
		}
		childRel := filepath.Join(rel, e.Name())
		node := FileNodeDTO{
			Name: e.Name(),
			Path: childRel,
		}
		if e.IsDir() {
			node.Type = "folder"
			node.Children = buildTree(root, childRel, depth+1, maxDepth)
		} else {
			node.Type = "file"
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// FileTree handles GET /v1/projects/{name}/files.
func (h *Handler) FileTree(w http.ResponseWriter, r *http.Request) {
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

	var tree []FileNodeDTO
	for _, repo := range p.Repositories {
		if repo.LocalPath == "" {
			continue
		}
		tree = buildTree(repo.LocalPath, "", 0, 6)
		break // use the first repository
	}

	httputil.WriteJSON(w, http.StatusOK, FileTreeResponse{Tree: tree})
}

// FileContent handles GET /v1/projects/{name}/files/{path...}.
func (h *Handler) FileContent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	filePath := r.PathValue("path")
	if name == "" || filePath == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project name and file path required")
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

	for _, repo := range p.Repositories {
		if repo.LocalPath == "" {
			continue
		}
		// Prevent path traversal
		abs := filepath.Join(repo.LocalPath, filepath.Clean(filePath))
		if !strings.HasPrefix(abs, repo.LocalPath) {
			httputil.WriteError(w, http.StatusBadRequest, "invalid path")
			return
		}

		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			httputil.WriteError(w, http.StatusNotFound, "file not found")
			return
		}
		// Limit to 1MB
		if info.Size() > 1<<20 {
			httputil.WriteError(w, http.StatusBadRequest, "file too large")
			return
		}

		data, err := os.ReadFile(abs)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, "read file: "+err.Error())
			return
		}

		httputil.WriteJSON(w, http.StatusOK, FileContentResponse{
			Path:    filePath,
			Content: string(data),
		})
		return
	}

	httputil.WriteError(w, http.StatusNotFound, "no repositories found")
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
