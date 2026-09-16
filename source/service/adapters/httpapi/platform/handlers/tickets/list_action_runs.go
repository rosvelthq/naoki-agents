package tickets

import (
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listactionruns "naokiagents/service/core/application/usecases/tickets/resources/actionruns/list"
	"naokiagents/service/infrastructure/di"
)

type ActionRunDTO struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"projectId"`
	TicketID      string    `json:"ticketId"`
	ActionKind    string    `json:"actionKind"`
	OccurrenceKey string    `json:"occurrenceKey"`
	Status        string    `json:"status"`
	CurrentStep   string    `json:"currentStep"`
	JobID         string    `json:"jobId"`
	ErrorCode     string    `json:"errorCode"`
	ErrorMessage  string    `json:"errorMessage"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (h *Handler) ListActionRuns(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	projectID := r.PathValue("projectId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := di.MustGet[*listactionruns.UseCase](scope).Execute(r.Context(), listactionruns.Command{
		ProjectID: projectID,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]ActionRunDTO, len(resp.Items))
	for i, run := range resp.Items {
		items[i] = ActionRunDTO{
			ID:            run.ID,
			ProjectID:     run.ProjectID,
			TicketID:      run.TicketID,
			ActionKind:    string(run.ActionKind),
			OccurrenceKey: run.OccurrenceKey,
			Status:        string(run.Status),
			CurrentStep:   run.CurrentStep,
			JobID:         run.JobID,
			ErrorCode:     run.ErrorCode,
			ErrorMessage:  run.ErrorMessage,
			CreatedAt:     run.CreatedAt,
			UpdatedAt:     run.UpdatedAt,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[ActionRunDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
