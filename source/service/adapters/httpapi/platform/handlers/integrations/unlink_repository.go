package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	unlinkrepository "naokiagents/service/core/application/usecases/vcs/repositories/unlink"
)

func (h *Handler) UnlinkRepository(w http.ResponseWriter, r *http.Request) {
	if h.unlinkRepository == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "github repository linking is not configured")
		return
	}
	orgID, ok := authctx.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusBadRequest, "missing organization context")
		return
	}
	projectID := r.PathValue("projectId")
	linkID := r.PathValue("linkId")
	if projectID == "" || linkID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id and link id are required")
		return
	}

	_, err := h.unlinkRepository.Execute(r.Context(), unlinkrepository.Command{
		OrganizationID: orgID,
		ProjectID:      projectID,
		LinkID:         linkID,
	})
	if err != nil {
		switch {
		case errors.Is(err, unlinkrepository.ErrProjectNotFound), errors.Is(err, unlinkrepository.ErrLinkNotFound):
			httputil.WriteError(w, http.StatusNotFound, err.Error())
		default:
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
