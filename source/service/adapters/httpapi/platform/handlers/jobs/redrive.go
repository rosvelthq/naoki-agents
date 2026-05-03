package jobs

import (
	"encoding/json"
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	redrivejob "naokiagents/service/core/application/usecases/jobs/redrive"
)

// redriveRequest is the JSON body for POST /v1/jobs/{id}/redrive.
type redriveRequest struct {
	ResetAttempt bool `json:"resetAttempt"`
	Force        bool `json:"force"`
}

// Redrive handles `POST /v1/jobs/{id}/redrive`.
func (h *Handler) Redrive(w http.ResponseWriter, r *http.Request) {
	if h.redrive == nil {
		httputil.WriteError(w, http.StatusServiceUnavailable, "redrive not available (job queue disabled)")
		return
	}
	jobID := r.PathValue("jobId")
	if jobID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "jobId path parameter is required")
		return
	}

	var req redriveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	_, err := h.redrive.Execute(r.Context(), redrivejob.Command{
		JobID:        jobID,
		ResetAttempt: req.ResetAttempt,
		Force:        req.Force,
	})
	if err != nil {
		switch {
		case errors.Is(err, redrivejob.ErrNotRedriveable):
			httputil.WriteError(w, http.StatusConflict, err.Error())
		case errors.Is(err, redrivejob.ErrUnworkableNoForce):
			httputil.WriteError(w, http.StatusConflict, err.Error())
		default:
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	httputil.WriteJSON(w, http.StatusNoContent, nil)
}
