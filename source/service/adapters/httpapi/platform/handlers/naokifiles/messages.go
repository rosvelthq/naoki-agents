package naokifiles

import (
	"errors"
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) resolveLabThread(r *http.Request, threadID string) error {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return err
	}
	oid := di.MustGet[input.CurrentOrganization](scope).ID()
	repo := di.MustGet[output.NaokifileThreadRepository](scope)
	row, err := repo.GetByThread(r.Context(), oid, threadID)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("thread not found")
	}
	if row.ProjectID != r.PathValue("projectId") || row.RepositoryID != r.PathValue("repositoryId") {
		return errors.New("thread not found")
	}
	return nil
}

func (h *Handler) CreateThreadMessage(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	threadID := r.PathValue("threadId")
	if err := h.resolveLabThread(r, threadID); err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Message == "" {
		httputil.WriteError(w, http.StatusBadRequest, "message is required")
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	accountID := ""
	if acct != nil {
		accountID = acct.ID
	}
	uc := di.MustGet[*createmessage.UseCase](scope)
	resp, err := uc.Execute(r.Context(), createmessage.Command{
		AccountID: accountID,
		ThreadID:  threadID,
		Message:   req.Message,
	})
	if err != nil {
		if errors.Is(err, ticket.ErrHumanMessageNotAllowed) {
			httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeErr(w, err, http.StatusBadRequest)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, map[string]any{"id": resp.ID})
}

func (h *Handler) ListThreadMessages(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	threadID := r.PathValue("threadId")
	if err := h.resolveLabThread(r, threadID); err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	uc := di.MustGet[*listmessages.UseCase](scope)
	resp, err := uc.Execute(r.Context(), listmessages.Command{
		ThreadID: threadID,
		Offset:   0,
		Limit:    limit,
	})
	if err != nil {
		writeErr(w, err, http.StatusInternalServerError)
		return
	}
	items := make([]map[string]any, 0, len(resp.Items))
	for _, item := range resp.Items {
		items = append(items, map[string]any{
			"id":         item.ID,
			"role":       item.Author,
			"message":    item.Message,
			"kind":       item.Kind,
			"created_at": item.CreatedAt,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"messages": items, "total": resp.Total})
}
