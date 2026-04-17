package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	linkrepository "naokiagents/service/core/application/usecases/integrations/github/linkrepository"
	listrepositorylinks "naokiagents/service/core/application/usecases/integrations/github/listrepositorylinks"
)

// LinkRepository persists a repo→project binding after the live OAuth check
// proves the user can see the repo under the given installation (plan 07
// step 5). Route is tenant-scoped (X-Organization-Id) so middleware proves
// org membership *before* this handler runs.
func (h *Handler) LinkRepository(w http.ResponseWriter, r *http.Request) {
	if h.linkRepository == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "github repository linking is not configured")
		return
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	orgID, ok := authctx.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusBadRequest, "missing organization context")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id is required")
		return
	}

	var req LinkRepositoryRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ExternalInstallationID == "" || req.RepoID == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "external_installation_id and repo_id are required")
		return
	}

	resp, err := h.linkRepository.Execute(r.Context(), linkrepository.Command{
		UserID:                 acct.ID,
		OrganizationID:         orgID,
		ProjectID:              projectID,
		ExternalInstallationID: req.ExternalInstallationID,
		RepoID:                 req.RepoID,
		RequireAdmin:           req.RequireAdmin,
	})
	if err != nil {
		writeLinkError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, LinkRepositoryResponse{
		LinkID:         resp.LinkID,
		ProjectID:      resp.ProjectID,
		OrganizationID: resp.OrganizationID,
		InstallationID: resp.InstallationID,
		RepoID:         resp.RepoID,
		RepoFullName:   resp.RepoFullName,
	})
}

// ListRepositoryLinks returns the persisted links for the given project.
// Tenant scoping happens upstream (orgMw) and in the SQL itself.
func (h *Handler) ListRepositoryLinks(w http.ResponseWriter, r *http.Request) {
	if h.listRepositoryLinks == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "github repository linking is not configured")
		return
	}
	orgID, ok := authctx.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusBadRequest, "missing organization context")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id is required")
		return
	}
	resp, err := h.listRepositoryLinks.Execute(r.Context(), listrepositorylinks.Command{
		OrganizationID: orgID, ProjectID: projectID,
	})
	if err != nil {
		if errors.Is(err, listrepositorylinks.ErrProjectNotFound) {
			httputil.WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := ListRepositoryLinksResponse{
		Links: make([]RepositoryLinkDTO, 0, len(resp.Links)),
	}
	for _, l := range resp.Links {
		out.Links = append(out.Links, RepositoryLinkDTO{
			ID:              l.ID,
			ProjectID:       l.ProjectID,
			InstallationID:  l.InstallationID,
			Provider:        l.Provider,
			RepoID:          l.RepoID,
			RepoFullName:    l.RepoFullName,
			CreatedByUserID: l.CreatedByUserID,
			CreatedAt:       l.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		})
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}

// writeLinkError maps usecase sentinel errors to HTTP status codes. Generic
// "not linkable" and "permission too low" stay as 403 so a hostile client
// cannot distinguish them; more specific errors (404 for project/install)
// are still safe because the caller already proved tenant membership.
func writeLinkError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, linkrepository.ErrProjectNotFound):
		httputil.WriteError(w, http.StatusNotFound, "project not found in this organization")
	case errors.Is(err, linkrepository.ErrInstallationUnknown):
		httputil.WriteError(w, http.StatusNotFound, "installation is not registered in Naoki")
	case errors.Is(err, linkrepository.ErrNoIdentity):
		httputil.WriteError(w, http.StatusForbidden, "connect GitHub first")
	case errors.Is(err, linkrepository.ErrRepoNotLinkable):
		httputil.WriteError(w, http.StatusForbidden, "you cannot link this repository under this installation")
	case errors.Is(err, linkrepository.ErrPermissionTooLow):
		httputil.WriteError(w, http.StatusForbidden, "you do not have the required permission on this repository")
	case errors.Is(err, linkrepository.ErrAlreadyLinked):
		httputil.WriteError(w, http.StatusConflict, "repository is already linked to this project")
	default:
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
	}
}
