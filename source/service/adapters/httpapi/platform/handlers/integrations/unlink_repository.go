package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	uncreate "naokiagents/service/core/application/usecases/vcs/resources/links/delete"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UnlinkRepository(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*uncreate.UseCase](scope)
	projectID := r.PathValue("projectId")
	linkID := r.PathValue("linkId")
	if projectID == "" || linkID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id and link id are required")
		return
	}

	_, err = uc.Execute(r.Context(), uncreate.Command{
		ProjectID: projectID,
		LinkID:    linkID,
	})
	if err != nil {
		switch {
		case errors.Is(err, uncreate.ErrProjectNotFound), errors.Is(err, uncreate.ErrLinkNotFound):
			httputil.WriteError(w, http.StatusNotFound, err.Error())
		default:
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
