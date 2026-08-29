package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	"naokiagents/service/core/application/usecases/vcs/resources/links/create"
	list "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/infrastructure/di"
)

// LinkRepository persists a repo→project binding after the live OAuth check
// proves the user can see the repo under the given installation (plan 07
// step 5). Route is organization-scoped (X-Organization-Id) so middleware proves
// org membership *before* this handler runs.
func (h *Handler) LinkRepository(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*create.UseCase](scope)

	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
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

	resp, err := uc.Execute(r.Context(), create.Command{
		UserID:                 acct.ID,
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
		InstallationID: resp.InstallationID,
		RepoID:         resp.RepoID,
		RepoFullName:   resp.RepoFullName,
	})
}

// ListRepositoryLinks returns the persisted links for the given project.
// Organization scoping happens upstream (orgMw) and in the SQL itself.
func (h *Handler) ListRepositoryLinks(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*list.UseCase](scope)
	projectID := r.PathValue("projectId")
	if projectID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id is required")
		return
	}

	resp, err := uc.Execute(r.Context(), list.Command{ProjectID: projectID})
	if err != nil {
		if errors.Is(err, list.ErrProjectNotFound) {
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
		dto := RepositoryLinkDTO{
			ID:              l.ID,
			ProjectID:       l.ProjectID,
			InstallationID:  l.InstallationID,
			Provider:        l.Provider,
			RepositoryID:    l.RepositoryID,
			RepoID:          l.RepoID,
			RepoFullName:    l.RepoFullName,
			DefaultBranch:   l.DefaultBranch,
			CreatedByUserID: l.CreatedByUserID,
			CreatedAt:       l.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			NaokifileStatus: l.NaokifileStatus,
		}
		if l.NaokifileError != "" {
			errText := l.NaokifileError
			dto.NaokifileError = &errText
		}
		if l.NaokifileEvaluatedAt != nil {
			evalAt := l.NaokifileEvaluatedAt.UTC().Format("2006-01-02T15:04:05Z")
			dto.NaokifileEvaluatedAt = &evalAt
		}
		out.Links = append(out.Links, dto)
	}

	httputil.WriteJSON(w, http.StatusOK, out)
}

// writeLinkError maps usecase sentinel errors to HTTP status codes. Generic
// "not linkable" and "permission too low" stay as 403 so a hostile client
// cannot distinguish them; more specific errors (404 for project/install)
// are still safe because the caller already proved organization membership.
func writeLinkError(w http.ResponseWriter, err error) {
	var reached *billing.ErrLimitReached
	if errors.As(err, &reached) {
		usecasehttperr.WriteUseCaseError(w, err, "link repository")
		return
	}
	switch {
	case errors.Is(err, create.ErrProjectNotFound):
		httputil.WriteError(w, http.StatusNotFound, "project not found in this organization")
	case errors.Is(err, create.ErrInstallationUnknown):
		httputil.WriteError(w, http.StatusNotFound, "installation is not registered in Naoki")
	case errors.Is(err, create.ErrNoIdentity):
		httputil.WriteError(w, http.StatusForbidden, "connect GitHub first")
	case errors.Is(err, create.ErrRepoNotLinkable):
		httputil.WriteError(w, http.StatusForbidden, "you cannot link this repository under this installation")
	case errors.Is(err, create.ErrPermissionTooLow):
		httputil.WriteError(w, http.StatusForbidden, "you do not have the required permission on this repository")
	case errors.Is(err, create.ErrAlreadyLinked):
		httputil.WriteError(w, http.StatusConflict, "repository is already linked to this project")
	default:
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
	}
}
