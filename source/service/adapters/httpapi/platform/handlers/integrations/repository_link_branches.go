package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listbranches "naokiagents/service/core/application/usecases/vcs/resources/links/listbranches"
	updatebranch "naokiagents/service/core/application/usecases/vcs/resources/links/updatebranch"
	"naokiagents/service/infrastructure/di"
)

// ListRepositoryLinkBranches returns the branches of the repo attached to the
// given link, fetched live from GitHub using the caller's OAuth token.
func (h *Handler) ListRepositoryLinkBranches(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*listbranches.UseCase](scope)

	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	linkID := r.PathValue("linkId")
	if linkID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "link id is required")
		return
	}

	resp, err := uc.Execute(r.Context(), listbranches.Command{
		UserID: acct.ID,
		LinkID: linkID,
	})
	if err != nil {
		switch {
		case errors.Is(err, listbranches.ErrLinkNotFound):
			httputil.WriteError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, listbranches.ErrNoIdentity):
			httputil.WriteError(w, http.StatusForbidden, "connect GitHub first")
		default:
			httputil.WriteError(w, http.StatusBadGateway, err.Error())
		}
		return
	}

	branches := resp.Branches
	if branches == nil {
		branches = []string{}
	}
	httputil.WriteJSON(w, http.StatusOK, ListRepositoryLinkBranchesResponse{Branches: branches})
}

// UpdateRepositoryLinkBranch sets the default_branch on the given link.
func (h *Handler) UpdateRepositoryLinkBranch(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*updatebranch.UseCase](scope)

	projectID := r.PathValue("projectId")
	linkID := r.PathValue("linkId")
	if projectID == "" || linkID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id and link id are required")
		return
	}

	var req UpdateRepositoryLinkBranchRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Branch == "" {
		httputil.WriteError(w, http.StatusBadRequest, "branch is required")
		return
	}

	_, err = uc.Execute(r.Context(), updatebranch.Command{
		ProjectID: projectID,
		LinkID:    linkID,
		Branch:    req.Branch,
	})
	if err != nil {
		switch {
		case errors.Is(err, updatebranch.ErrProjectNotFound), errors.Is(err, updatebranch.ErrLinkNotFound):
			httputil.WriteError(w, http.StatusNotFound, err.Error())
		default:
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
