package naokifiles

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createthread "naokiagents/service/core/application/usecases/threads/resources/naokifilethreads/create"
	listthreads "naokiagents/service/core/application/usecases/threads/resources/naokifilethreads/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateThread(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid := di.MustGet[input.CurrentOrganization](scope).ID()
	acct, _ := authctx.AccountFromContext(r.Context())
	var req struct {
		Title string `json:"title"`
	}
	_ = httputil.DecodeBody(r, &req)
	createdBy := ""
	if acct != nil {
		createdBy = acct.ID
	}
	uc := di.MustGet[*createthread.UseCase](scope)
	resp, err := uc.Execute(r.Context(), createthread.Command{
		OrganizationID: oid,
		ProjectID:      r.PathValue("projectId"),
		RepositoryID:   r.PathValue("repositoryId"),
		Title:          req.Title,
		CreatedBy:      createdBy,
	})
	if err != nil {
		writeErr(w, err, http.StatusBadRequest)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, map[string]any{
		"thread_id":     resp.Thread.ThreadID,
		"project_id":    resp.Thread.ProjectID,
		"repository_id": resp.Thread.RepositoryID,
		"created_at":    resp.Thread.CreatedAt,
	})
}

func (h *Handler) ListThreads(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid := di.MustGet[input.CurrentOrganization](scope).ID()
	uc := di.MustGet[*listthreads.UseCase](scope)
	resp, err := uc.Execute(r.Context(), listthreads.Command{
		OrganizationID: oid,
		ProjectID:      r.PathValue("projectId"),
		RepositoryID:   r.PathValue("repositoryId"),
	})
	if err != nil {
		writeErr(w, err, http.StatusInternalServerError)
		return
	}
	items := make([]map[string]any, 0, len(resp.Threads))
	for _, th := range resp.Threads {
		items = append(items, map[string]any{
			"thread_id":     th.ThreadID,
			"project_id":    th.ProjectID,
			"repository_id": th.RepositoryID,
			"created_at":    th.CreatedAt,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"threads": items})
}
