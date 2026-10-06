package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	evaluatelink "naokiagents/service/core/application/usecases/vcs/resources/links/evaluate"
	"naokiagents/service/infrastructure/di"
)

// EvaluateRepositoryLink re-runs the NAOKIFILE evaluation (repository setup)
// of the repo attached to the given link. 202 either way: the evaluation is
// queued now, or one already is.
func (h *Handler) EvaluateRepositoryLink(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc, err := di.Get[*evaluatelink.UseCase](scope)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "repository evaluation is not available")
		return
	}

	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	projectID := r.PathValue("projectId")
	linkID := r.PathValue("linkId")
	if projectID == "" || linkID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id and link id are required")
		return
	}

	resp, err := uc.Execute(r.Context(), evaluatelink.Command{
		ProjectID: projectID,
		LinkID:    linkID,
		AccountID: acct.ID,
	})
	if err != nil {
		switch {
		case errors.Is(err, evaluatelink.ErrProjectNotFound), errors.Is(err, evaluatelink.ErrLinkNotFound):
			httputil.WriteError(w, http.StatusNotFound, err.Error())
		default:
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	httputil.WriteJSON(w, http.StatusAccepted, EvaluateRepositoryLinkResponse{Status: resp.Status})
}
