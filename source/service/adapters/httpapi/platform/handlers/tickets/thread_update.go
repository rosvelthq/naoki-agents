package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	updatethread "naokiagents/service/core/application/usecases/tickets/resources/threads/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UpdateThread(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("threadId")
	projectID, err := h.projectIDByThread(r, threadID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	var req UpdateThreadRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	// An explicit null assignedAgentId clears the agent; omitting it leaves it as-is.
	clearAgent := req.AssignedAgentID != nil && *req.AssignedAgentID == ""
	agent := req.AssignedAgentID
	if clearAgent {
		agent = nil
	}

	uc := di.MustGet[*updatethread.UseCase](scope)
	if _, err := uc.Execute(r.Context(), updatethread.Command{
		ThreadID:        threadID,
		Name:            req.Name,
		AssignedAgentID: agent,
		ClearAgent:      clearAgent,
		MemberIDs:       req.MemberIDs,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
