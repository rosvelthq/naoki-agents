package sessions

import (
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/create"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*createsession.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), createsession.Command{
		AccountID:   accountID,
		ProjectID:   r.PathValue("projectId"),
		Name:        req.Name,
		Description: req.Description,
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, SessionDTO{
		ID:           resp.ID,
		Name:         resp.Name,
		Description:  resp.Description,
		Status:       resp.Status,
		Substatus:    resp.Substatus,
		Kind:         "INTERACTIVE",
		ChatThreadID: resp.ChatThreadID,
	})
}
