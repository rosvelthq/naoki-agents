package repositories

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/domain/template"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// Handler hosts the repository initialization and template marketplace endpoints.
type Handler struct {
	templates output.TemplateRepository
	vcsReady  bool
}

// NewHandler wires the repositories handler. vcsReady indicates hosted/async
// repository initialization is configured.
func NewHandler(templates output.TemplateRepository, vcsReady bool) *Handler {
	return &Handler{templates: templates, vcsReady: vcsReady}
}

// InitializeRepositoryEnabled reports whether the async repository
// initialization endpoint is wired.
func (h *Handler) InitializeRepositoryEnabled() bool {
	return h.vcsReady
}

// ---- Repository initialization ----

// InitializeRequest is the HTTP body for POST /v1/projects/{projectId}/repositories/initialize.
type InitializeRequest struct {
	InstallationID string `json:"installation_id"`
	TemplateID     string `json:"template_id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Private        bool   `json:"private"`
}

// InitializeResponse is the HTTP body returned on successful enqueue.
type InitializeResponse struct {
	JobID string `json:"job_id"`
	// SetupID is the pending repository the project shows until it is linked.
	SetupID string `json:"setup_id,omitempty"`
}

// Initialize handles POST /v1/projects/{projectId}/repositories/initialize.
func (h *Handler) Initialize(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	initializeUC := di.MustGet[*initializerepo.UseCase](scope)

	var req InitializeRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	if !isValidRepoName(req.Name) {
		httputil.WriteError(w, http.StatusBadRequest, "name must be 1-100 characters and contain only alphanumeric, hyphen, underscore, or dot characters")
		return
	}
	if req.TemplateID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "template_id is required")
		return
	}

	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	userID := acct.ID
	org := di.MustGet[input.CurrentOrganization](scope)
	projectID := r.PathValue("projectId")

	if maxLen := maxRepoNameLength(req.InstallationID, org.ID()); len(req.Name) > maxLen {
		httputil.WriteError(w, http.StatusBadRequest,
			fmt.Sprintf("name exceeds maximum length of %d characters", maxLen))
		return
	}

	resp, err := initializeUC.Execute(r.Context(), initializerepo.Command{
		UserID:         userID,
		ProjectID:      projectID,
		InstallationID: req.InstallationID,
		TemplateID:     req.TemplateID,
		Name:           req.Name,
		Description:    req.Description,
		Private:        req.Private,
	})
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, initializerepo.ErrProjectNotFound),
			errors.Is(err, initializerepo.ErrTemplateNotFound),
			errors.Is(err, initializerepo.ErrInstallationUnknown):
			status = http.StatusNotFound
		}
		httputil.WriteError(w, status, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusAccepted, InitializeResponse{
		JobID:   resp.JobID,
		SetupID: resp.SetupID,
	})
}

// ---- Template marketplace ----

// TemplateResponse is the HTTP body for a single template.
// Naokifile is the raw YAML body — do not store secrets in template
// NAOKIFILEs, as this field is returned to all authenticated callers.
type TemplateResponse struct {
	ID           string `json:"id"`
	PackageID    string `json:"package_id"`
	Version      int    `json:"version"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Naokifile    string `json:"naokifile"`
	PublishedAt  string `json:"published_at,omitempty"`
	DeprecatedAt string `json:"deprecated_at,omitempty"`
}

// ListTemplates handles GET /v1/templates.
func (h *Handler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	offset, limit := httputil.PaginationFromRequest(r)
	templates, total, err := h.templates.ListLatest(r.Context(), nil, offset, limit)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]TemplateResponse, 0, len(templates))
	for _, t := range templates {
		items = append(items, mapTemplateToResponse(t))
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"templates": items,
		"total":     total,
	})
}

// GetTemplate handles GET /v1/templates/{packageId}.
func (h *Handler) GetTemplate(w http.ResponseWriter, r *http.Request) {
	packageID := r.PathValue("packageId")
	t, err := h.templates.GetLatestByPackageID(r.Context(), packageID)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t == nil {
		httputil.WriteError(w, http.StatusNotFound, "template not found")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, mapTemplateToResponse(*t))
}

// ListTemplateVersions handles GET /v1/templates/{packageId}/versions.
func (h *Handler) ListTemplateVersions(w http.ResponseWriter, r *http.Request) {
	packageID := r.PathValue("packageId")
	versions, err := h.templates.ListVersions(r.Context(), packageID)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]TemplateResponse, 0, len(versions))
	for _, t := range versions {
		items = append(items, mapTemplateToResponse(t))
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"versions": items})
}

func mapTemplateToResponse(t template.Template) TemplateResponse {
	r := TemplateResponse{
		ID:          t.ID,
		PackageID:   t.PackageID,
		Version:     t.Version,
		Name:        t.Name,
		Description: t.Description,
		Naokifile:   t.Naokifile,
	}
	if t.PublishedAt != nil {
		r.PublishedAt = t.PublishedAt.Format(time.RFC3339)
	}
	if t.DeprecatedAt != nil {
		r.DeprecatedAt = t.DeprecatedAt.Format(time.RFC3339)
	}
	return r
}

var validRepoName = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9_.-]{0,98}[a-zA-Z0-9])?$`).MatchString

func isValidRepoName(name string) bool {
	return validRepoName(name) && !strings.Contains(name, "..")
}

// maxRepoNameLength returns the maximum allowed length for a repository name.
// When the repository is hosted by Naoki (no user-provided installation),
// the organization ID prefix is subtracted to leave room for "{orgID}__".
func maxRepoNameLength(installationID, orgID string) int {
	if installationID == "" && orgID != "" {
		prefixLen := len(orgID) + 2
		if max := 100 - prefixLen; max >= 1 {
			return max
		}
		return 1
	}
	return 100
}
