package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	retrysetup "naokiagents/service/core/application/usecases/vcs/resources/setups/retry"
	"naokiagents/service/infrastructure/di"
)

type RetryRepositorySetupResponse struct {
	SetupID string `json:"setup_id"`
	JobID   string `json:"job_id"`
}

// RetryRepositorySetup queues a failed repository setup again with the
// request the person originally made.
func (h *Handler) RetryRepositorySetup(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc, err := di.Get[*retrysetup.UseCase](scope)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "repository setups are not available")
		return
	}
	projectID := r.PathValue("projectId")
	setupID := r.PathValue("setupId")
	if projectID == "" || setupID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id and setup id are required")
		return
	}

	resp, err := uc.Execute(r.Context(), retrysetup.Command{ProjectID: projectID, SetupID: setupID})
	if err != nil {
		switch {
		case errors.Is(err, retrysetup.ErrSetupNotFound):
			httputil.WriteError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, retrysetup.ErrNotRetryable):
			httputil.WriteError(w, http.StatusConflict, err.Error())
		default:
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	httputil.WriteJSON(w, http.StatusAccepted, RetryRepositorySetupResponse{SetupID: resp.SetupID, JobID: resp.JobID})
}
